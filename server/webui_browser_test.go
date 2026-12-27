package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestWebUIInBrowser opens the pages in a browser without a window and checks what their scripts do:
// the three windows, the focus, Tab, and the steps of the buttons. The cases are in
// testdata/webui_browser_test.js, which is added to the pages only here.
func TestWebUIInBrowser(t *testing.T) {
	browser := findBrowser()
	if browser == "" {
		// The release workflow sets this, so a release never goes out with this test skipped.
		if os.Getenv("FLYCLIP_REQUIRE_BROWSER") != "" {
			t.Fatal("neither Microsoft Edge nor Google Chrome is found, and FLYCLIP_REQUIRE_BROWSER is set")
		}
		t.Skip("neither Microsoft Edge nor Google Chrome is found; the scripts of the pages are not checked")
	}

	site := &browserTestSite{t: t, done: make(chan struct{})}
	server := httptest.NewServer(site)
	defer server.Close()
	browserError := runBrowser(t, browser, server.URL+"/test/open?page=/&case=-1", site.done)

	site.mu.Lock()
	defer site.mu.Unlock()
	for _, result := range site.results {
		t.Run(result.Name, func(t *testing.T) {
			for _, problem := range result.Problems {
				t.Error(problem)
			}
		})
	}
	if browserError != nil {
		t.Errorf("%d cases ran, then the browser failed: %v", len(site.results), browserError)
	}
}

func findBrowser() string {
	for _, program := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
		for _, dir := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
			path := filepath.Join(os.Getenv(dir), program)
			if info, err := os.Stat(path); err == nil && !info.IsDir() {
				return path
			}
		}
	}
	return ""
}

// runBrowser opens address and returns when the browser has closed. It closes by itself once the page
// is loaded, which is after done (see "/test/wait").
func runBrowser(t *testing.T, browser, address string, done <-chan struct{}) error {
	// Not t.TempDir: the last processes of the browser can hold the files a little longer than that waits.
	profile, err := os.MkdirTemp("", "flyclip-browser-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		var err error
		for range 100 {
			if err = os.RemoveAll(profile); err == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Errorf("the browser left its files behind: %v", err)
	}()

	cmd := exec.Command(browser,
		"--headless=new", "--dump-dom", "--user-data-dir="+profile,
		"--no-first-run", "--no-default-browser-check", "--disable-extensions", "--disable-sync",
		"--disable-background-networking", "--disable-component-update", "--disable-gpu",
		"--do-not-de-elevate", // on GitHub: must stay the process that is started here
		address)
	var output bytes.Buffer
	cmd.Stderr = &output
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	stop := func() {
		// With the child processes, which Process.Kill would leave.
		if err := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run(); err != nil {
			_ = cmd.Process.Kill()
		}
		<-exited
	}
	select {
	case <-done:
	case err := <-exited:
		return fmt.Errorf("it closed too early (%v): %s", err, output.String())
	case <-time.After(2 * time.Minute):
		stop()
		return fmt.Errorf("it took too long: %s", output.String())
	}
	select {
	case <-exited: // the exit code says nothing about the cases
	case <-time.After(15 * time.Second):
		stop()
	}
	return nil
}

type browserTestResult struct {
	Name     string   `json:"name"`
	Problems []string `json:"problems"`
	Last     bool     `json:"last"`
}

// browserTestSite is the Web UI with the test script in its pages.
type browserTestSite struct {
	t    *testing.T
	done chan struct{} // closed after the last case

	mu      sync.Mutex
	ui      *WebUIServer // of the case that is running
	number  string       // of that case
	results []browserTestResult
}

func (s *browserTestSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/test/open":
		s.openCase(w, r)
		return
	case "/test/script.js":
		http.ServeFile(w, r, filepath.Join("testdata", "webui_browser_test.js"))
		return
	case "/test/wait":
		// A picture in every page. The browser prints the page and closes when the page is loaded, so
		// this keeps it open until the last case is over.
		select {
		case <-s.done:
		case <-r.Context().Done():
		}
		return
	case "/test/result":
		s.takeResult(w, r)
		return
	}

	switch r.Header.Get("X-Test-Answer") {
	case "lost":
		panic(http.ErrAbortHandler) // drops the connection
	case "error":
		answer := map[string]any{"ok": false, "message": "Error from the test"}
		if r.Method == http.MethodPost { // see actionAnswer and logAPIResponse
			answer["is_error"] = true
		}
		writeJSONResponse(w, http.StatusInternalServerError, answer)
		return
	}

	s.mu.Lock()
	ui, number := s.ui, s.number
	s.mu.Unlock()
	if r.Method != http.MethodGet || (r.URL.Path != "/" && r.URL.Path != "/log") {
		ui.Handler().ServeHTTP(w, r)
		return
	}
	page := httptest.NewRecorder()
	ui.Handler().ServeHTTP(page, r)
	for name, values := range page.Header() {
		w.Header()[name] = values
	}
	w.WriteHeader(page.Code)
	body := strings.Replace(page.Body.String(), "<head>", `<head><script src="/test/script.js" data-case="`+number+`"></script>`, 1)
	body = strings.Replace(body, "</body>", `<img src="/test/wait" alt="" hidden></body>`, 1)
	_, _ = w.Write([]byte(body))
}

// openCase makes a new FlyClip for the next case and shows its page.
func (s *browserTestSite) openCase(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	ports := &stubPortSwitcher{failBind: query.Get("setup") == "port-busy"}
	ui, _ := newTestWebUI(s.t, "en", ports)
	ui.openFolder = func(string) error { return nil }
	if query.Get("setup") == "transfer" {
		if result := ui.startPairing(url.Values{}); !result.answer.OK {
			s.t.Errorf("start the transfer: %v", result.err)
		}
	}
	s.mu.Lock()
	s.ui, s.number = ui, query.Get("case")
	s.mu.Unlock()
	http.Redirect(w, r, query.Get("page"), http.StatusSeeOther)
}

func (s *browserTestSite) takeResult(w http.ResponseWriter, r *http.Request) {
	var result browserTestResult
	if err := json.NewDecoder(r.Body).Decode(&result); err != nil {
		s.t.Errorf("result of a case: %v", err)
	}
	s.mu.Lock()
	s.results = append(s.results, result)
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
	if result.Last {
		close(s.done)
	}
}
