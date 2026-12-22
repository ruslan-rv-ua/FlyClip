-- FlyClip plugin for SandFly screen reader (https://github.com/ruslan-rv-ua/FlyClip)
-- Clean template with empty default host and token.
-- When downloaded from FlyClip Web UI or Wi-Fi pairing, defaults and manifest labels
-- can be personalized via the trailing `-- flyclip:...` markers inside `manifest`.

local manifest = {
  id = 'flyclip',
  name = 'FlyClip',
  version = '0.2.0',
  author = 'ruslan-rv-ua',
  homepage = 'https://github.com/ruslan-rv-ua/FlyClip',
  description = 'Sync plain-text clipboard with a Windows PC over your local network.', -- flyclip:i18n-description
  minApiVersion = 7,
  testedApiVersion = 10,
  onDemand = true,
  -- clipboard: sf.clipboard.get/set. speech: sf.message. java: LAN TCP socket and encryption.
  -- screen: sf.screen.inputFocused (find the field to paste into). actions: perform('paste') on it.
  permissions = { 'clipboard', 'speech', 'java', 'screen', 'actions' },
  settings = {
    {
      key = 'host',
      type = 'text',
      title = 'PC IP address', -- flyclip:i18n-setting-host-title
      summary = 'Local IP address or hostname of your Windows PC (for example, 192.168.1.10).', -- flyclip:i18n-setting-host-summary
      default = '', -- flyclip:default-host
    },
    {
      key = 'port',
      type = 'number',
      title = 'LAN TCP port', -- flyclip:i18n-setting-port-title
      summary = 'Must match the LAN TCP port in FlyClip on Windows (1 to 65535).', -- flyclip:i18n-setting-port-summary
      default = 8765, -- flyclip:default-port
    },
    {
      key = 'token',
      type = 'text',
      title = 'Access token', -- flyclip:i18n-setting-token-title
      summary = 'Shared password or token configured in FlyClip on Windows.', -- flyclip:i18n-setting-token-summary
      default = '', -- flyclip:default-token
    },
  },
  commands = {
    {
      id = 'send_to_pc',
      title = 'Send to PC', -- flyclip:i18n-cmd-send-title
      overKeyboard = true,
    },
    {
      id = 'get_from_pc',
      title = 'Get from PC', -- flyclip:i18n-cmd-get-title
      overKeyboard = true,
    },
    {
      id = 'paste_from_pc',
      title = 'Paste from PC', -- flyclip:i18n-cmd-paste-title
      overKeyboard = true,
    },
  },
}

local TIMEOUT_MS = 5000 -- to connect and get an answer to the ping, then again for the request
local POLL_INTERVAL_MS = 25
local MAX_PAYLOAD_BYTES = 1024 * 1024 -- 1 MiB of JSON in a frame, the same limit as in the PC program
local READ_BUFFER_BYTES = 16384
local FALLBACK_LOCALE = 'en'
local VERBOSE_LOG = false -- flyclip:verbose-log

local OVERLAY_FOCUS_TIMEOUT_MS = 450
local OVERLAY_POLL_MS = 25
local OVERLAY_EMPTY_POLLS = 2 -- polls in a row with focus and no text that mean an empty clipboard
local OVERLAY_CLEANUP_TIMEOUT_MS = 200

-- Extensible spoken message catalog (decision-4). Add new languages by adding a table entry.
local TRANSLATIONS = {
  en = {
    sent = 'Sent to PC',
    received = 'Received from PC',
    clipboard_empty = 'Clipboard is empty',
    pc_clipboard_empty = 'PC clipboard is empty',
    not_configured = 'Set PC IP and token in FlyClip settings',
    invalid_port = 'Invalid port in FlyClip settings',
    java_required = 'FlyClip requires the java permission',
    clipboard_permission = 'FlyClip requires the clipboard permission',
    clipboard_read_error = 'Could not read clipboard',
    clipboard_write_error = 'Could not write to clipboard',
    busy = 'Sync already in progress',
    payload_too_large = 'Text is too large',
    unauthorized = 'Invalid access token',
    timeout = 'Connection to PC timed out',
    unreachable = 'Could not connect to PC',
    pc_clipboard_error = 'PC clipboard error',
    bad_response = 'Invalid response from PC',
    pasted = 'Pasted from PC',
    received_no_field = 'Received from PC, no text field',
    received_paste_failed = 'Received from PC, but could not paste',
    screen_permission = 'FlyClip requires the screen permission',
    actions_permission = 'FlyClip requires the actions permission',
  },
  uk = {
    sent = 'Надіслано на ПК',
    received = 'Отримано з ПК',
    clipboard_empty = 'Буфер обміну порожній',
    pc_clipboard_empty = 'Буфер ПК порожній',
    not_configured = 'Вкажіть IP ПК і токен у налаштуваннях FlyClip',
    invalid_port = 'Некоректний порт у налаштуваннях FlyClip',
    java_required = 'Плагіну FlyClip потрібен дозвіл java',
    clipboard_permission = 'Плагіну FlyClip потрібен дозвіл clipboard',
    clipboard_read_error = 'Не вдалося прочитати буфер обміну',
    clipboard_write_error = 'Не вдалося записати в буфер обміну',
    busy = 'Обмін уже виконується',
    payload_too_large = 'Текст занадто великий',
    unauthorized = 'Невірний токен доступу',
    timeout = 'Час очікування підключення до ПК вичерпано',
    unreachable = 'Не вдалося підключитися до ПК',
    pc_clipboard_error = 'Помилка буфера обміну на ПК',
    bad_response = 'Некоректна відповідь сервера ПК',
    pasted = 'Вставлено з ПК',
    received_no_field = 'Отримано з ПК, поля введення немає',
    received_paste_failed = 'Отримано з ПК, але вставити не вдалося',
    screen_permission = 'Плагіну FlyClip потрібен дозвіл screen',
    actions_permission = 'Плагіну FlyClip потрібен дозвіл actions',
  },
}

---------------------------------------------------------------------------------------------------
-- Localization & logging helpers

local function resolve_locale()
  local tag = nil
  if sf.language then
    local ok, lang = pcall(sf.language)
    if ok and type(lang) == 'string' and lang ~= '' then
      tag = lang
    end
  end
  if not tag and sf.locale then
    local ok, loc = pcall(sf.locale)
    if ok and type(loc) == 'string' and loc ~= '' then
      tag = loc
    end
  end
  if not tag then
    return FALLBACK_LOCALE
  end

  local normalized = tag:lower():gsub('_', '-')
  if TRANSLATIONS[normalized] then
    return normalized
  end
  local base = normalized:match('^([a-z]+)')
  if base and TRANSLATIONS[base] then
    return base
  end
  return FALLBACK_LOCALE
end

local function tr(key)
  local lang = resolve_locale()
  local dict = TRANSLATIONS[lang] or TRANSLATIONS[FALLBACK_LOCALE]
  return dict[key] or TRANSLATIONS[FALLBACK_LOCALE][key] or key
end

local function announce(key)
  if sf.message then
    sf.message(tr(key))
  elseif sf.speak then
    sf.speak(tr(key), { interrupt = true })
  end
end

local function log_warn(...)
  if sf.log and sf.log.warn then
    sf.log.warn(...)
  end
end

local function log_verbose(...)
  if not VERBOSE_LOG or not sf.log then
    return
  end
  local fn = sf.log.info or sf.log.debug or sf.log.warn
  if fn then
    fn(...)
  end
end

local function now_ms()
  if sf.clock then
    return sf.clock()
  end
  return math.floor(os.clock() * 1000)
end

local function is_permission_error(err)
  return tostring(err):lower():find('permission', 1, true) ~= nil
end

---------------------------------------------------------------------------------------------------
-- Settings & input validation

local function sanitize_host(raw)
  if type(raw) ~= 'string' then
    return ''
  end
  local h = raw:match('^%s*(.-)%s*$')
  h = h:gsub('^[Hh][Tt][Tt][Pp][Ss]?://', '')
  h = h:gsub('/+$', '')
  return h
end

local function parse_port(raw)
  local n = tonumber(raw)
  if not n or n ~= n or n == math.huge or n == -math.huge then
    return nil
  end
  if math.floor(n) ~= n or n < 1 or n > 65535 then
    return nil
  end
  return math.floor(n)
end

local function read_connection_config()
  local host = sanitize_host(sf.settings.get('host'))
  local token = sf.settings.get('token')
  if host == '' or type(token) ~= 'string' or token:match('%S') == nil then
    return nil, 'not_configured'
  end

  local port = parse_port(sf.settings.get('port'))
  if not port then
    return nil, 'invalid_port'
  end

  return { host = host, port = port, token = token }, nil
end

---------------------------------------------------------------------------------------------------
-- Encrypted frames (decision-5)
--
-- Every line, in both directions, is 'FC2:' .. Base64(nonce .. ciphertext .. tag): AES-256-GCM with
-- the key SHA-256(token) and a random nonce. The additional data is the nonce of the frame before it
-- on the same connection, so a recorded frame can't be opened anywhere else. The first frame has none
-- and is only ever a ping.

local FRAME_PREFIX = 'FC2:'
local NONCE_BYTES = 12
local TAG_BYTES = 16
local MAX_LINE_BYTES = #FRAME_PREFIX + (NONCE_BYTES + MAX_PAYLOAD_BYTES + TAG_BYTES + 2) // 3 * 4

local EXCHANGE_CLASSES = {
  'java.nio.channels.SocketChannel',
  'java.net.InetSocketAddress',
  'java.nio.ByteBuffer',
  'java.security.MessageDigest',
  'java.security.SecureRandom',
  'javax.crypto.Cipher',
  'javax.crypto.spec.GCMParameterSpec',
  'javax.crypto.spec.SecretKeySpec',
  'android.util.Base64',
}

-- Returns the classes by their short names.
local function import_exchange_classes()
  local J = {}
  for _, path in ipairs(EXCHANGE_CLASSES) do
    J[path:match('[^.]+$')] = java.import(path)
  end
  return J
end

-- Lua strings cross to Java and back as raw bytes, through a ByteBuffer: LuaJava damages emoji when
-- it makes a Java String.
local function to_java_bytes(J, str)
  local buf = J.ByteBuffer:allocate(#str)
  buf:put(str)
  return buf:array()
end

-- Encrypts and decrypts the frames of one connection in the order they are sent.
local function new_frame_cipher(J, token)
  local digest = J.MessageDigest:getInstance('SHA-256'):digest(to_java_bytes(J, token))
  local key = java.new(J.SecretKeySpec, digest, 'AES')
  local random = java.new(J.SecureRandom)
  local previous = nil -- the frame before, as Java bytes that start with its nonce

  -- `frame` starts with the nonce.
  local function new_cipher(mode, frame)
    local cipher = J.Cipher:getInstance('AES/GCM/NoPadding')
    cipher:init(mode, key, java.new(J.GCMParameterSpec, TAG_BYTES * 8, frame, 0, NONCE_BYTES))
    if previous then
      cipher:updateAAD(previous, 0, NONCE_BYTES)
    end
    return cipher
  end

  local function seal(payload)
    local nonce = J.ByteBuffer:allocate(NONCE_BYTES):array()
    random:nextBytes(nonce)
    local sealed = new_cipher(J.Cipher.ENCRYPT_MODE, nonce):doFinal(to_java_bytes(J, payload))
    local frame = J.ByteBuffer:allocate(NONCE_BYTES + #sealed)
    frame:put(nonce)
    frame:put(sealed)
    previous = frame:array()
    return FRAME_PREFIX .. J.Base64:encodeToString(previous, J.Base64.NO_WRAP)
  end

  -- Raises an error for a frame that is damaged, recorded earlier or made with another token.
  local function open(line)
    local frame = J.Base64:decode(line:sub(#FRAME_PREFIX + 1), J.Base64.NO_WRAP)
    local payload = new_cipher(J.Cipher.DECRYPT_MODE, frame):doFinal(frame, NONCE_BYTES, #frame - NONCE_BYTES)
    previous = frame
    return java.luaify(J.ByteBuffer:wrap(payload))
  end

  return { seal = seal, open = open }
end

-- Messages for the errors of the PC.
local ERROR_KEYS = {
  unauthorized = 'unauthorized',
  payload_too_large = 'payload_too_large',
  clipboard_error = 'pc_clipboard_error',
}

-- Returns the decoded answer of the PC, or nil and a TRANSLATIONS key.
--
-- A PC that can't decrypt the request answers without encryption. Anyone could forge that, so such
-- an answer only ever counts as an error.
local function read_answer(frames, line)
  local encrypted = line:sub(1, #FRAME_PREFIX) == FRAME_PREFIX
  if encrypted then
    local open_ok, payload = pcall(frames.open, line)
    if not open_ok then
      log_warn('Response decryption failed:', tostring(payload))
      return nil, 'bad_response'
    end
    line = payload
  end

  local dec_ok, answer = pcall(json.decode, line)
  if not dec_ok or type(answer) ~= 'table' then
    log_warn('Malformed JSON response, bytes=' .. tostring(#line))
    return nil, 'bad_response'
  end
  if encrypted and answer.ok == true then
    return answer, nil
  end

  log_warn('Server rejected the request:', tostring(answer.error))
  return nil, ERROR_KEYS[answer.error] or 'bad_response'
end

---------------------------------------------------------------------------------------------------
-- Non-blocking LAN TCP transport (SocketChannel + sf.sleep + optional NetworkForeground)

local function acquire_network_foreground()
  local ok, nf = pcall(java.import, 'io.github.aaron_gh.sandfly.screenreader.network.NetworkForeground')
  if not ok or not nf then
    return nil
  end
  local started = now_ms()
  local acq_ok, lease = pcall(function()
    return nf:acquire()
  end)
  if not acq_ok then
    log_warn('NetworkForeground acquire failed:', tostring(lease))
    return nil
  end
  -- If HyperOS waited to lift a background network block, yield once to reset CALL_LIMIT_MS.
  if now_ms() - started > 200 then
    sf.sleep(10)
  end
  return lease
end

local function release_network_foreground(lease)
  if lease then
    pcall(function()
      lease:release()
    end)
  end
end

local function classify_io_error(err)
  local msg = tostring(err or ''):lower()
  if msg:find('timeout', 1, true) or msg:find('timed out', 1, true) then
    return 'timeout'
  end
  return 'unreachable'
end

-- Sends `request` to the PC and returns the decoded answer, or nil and a TRANSLATIONS key.
--
-- A ping goes first on the same connection. The answer to it brings a random nonce from the PC, and
-- the request is bound to that nonce, so nobody can send a recorded request again.
local function exchange(cfg, request)
  local enc_ok, payload = pcall(json.encode, request)
  if not enc_ok or type(payload) ~= 'string' then
    return nil, 'bad_response'
  end
  if #payload > MAX_PAYLOAD_BYTES then
    return nil, 'payload_too_large'
  end

  local imp_ok, J = pcall(import_exchange_classes)
  if not imp_ok then
    log_warn('Java import failed:', tostring(J))
    return nil, 'java_required'
  end

  local lease = acquire_network_foreground()
  local channel = nil
  local step = 'TCP connect'
  local deadline = now_ms() + TIMEOUT_MS

  -- Gives the thread back to SandFly for a moment. Fails when the time is up.
  local function wait()
    if now_ms() >= deadline then
      error('timed out', 0)
    end
    sf.sleep(POLL_INTERVAL_MS)
  end

  local function connect()
    local target = cfg.host .. ':' .. tostring(cfg.port)
    log_verbose('tcp: connecting to', target)
    local addr = java.new(J.InetSocketAddress, cfg.host, cfg.port)
    if addr:isUnresolved() then
      error('unknown host ' .. cfg.host, 0)
    end
    channel = J.SocketChannel:open()
    channel:configureBlocking(false)
    channel:connect(addr)
    while not channel:finishConnect() do
      wait()
    end
    log_verbose('tcp: connected to', target)
  end

  local function write_line(line)
    local buf = J.ByteBuffer:wrap(to_java_bytes(J, line .. '\n'))
    while buf:hasRemaining() do
      if channel:write(buf) == 0 then
        wait()
      end
    end
    log_verbose('tcp: sent bytes=' .. tostring(#line))
  end

  -- Reads up to '\n' or the end of the stream. Returns nil if the line is too long.
  local function read_line()
    local buf = J.ByteBuffer:allocate(READ_BUFFER_BYTES)
    local chunks, total = {}, 0
    while true do
      buf:clear()
      local n = channel:read(buf)
      if n < 0 then
        break
      elseif n == 0 then
        wait()
      else
        buf:flip()
        local chunk = java.luaify(buf)
        local line_end = chunk:find('[\r\n]')
        chunks[#chunks + 1] = line_end and chunk:sub(1, line_end - 1) or chunk
        total = total + #chunks[#chunks]
        if total > MAX_LINE_BYTES then
          return nil
        end
        if line_end then
          break
        end
      end
    end
    log_verbose('tcp: received bytes=' .. tostring(total))
    return table.concat(chunks)
  end

  local ok, answer, err_key = pcall(function()
    connect()
    step = 'Encryption'
    local frames = new_frame_cipher(J, cfg.token)

    local function call(json_text)
      step = 'Encryption'
      local line = frames.seal(json_text)
      step = 'TCP write'
      write_line(line)
      step = 'TCP read'
      line = read_line()
      if not line then
        return nil, 'payload_too_large'
      end
      return read_answer(frames, line)
    end

    local pong, ping_err = call('{"op":"ping"}')
    if not pong then
      return nil, ping_err
    end
    deadline = now_ms() + TIMEOUT_MS
    return call(payload)
  end)

  if channel then
    pcall(function()
      channel:close()
    end)
  end
  release_network_foreground(lease)

  if not ok then
    log_warn(step .. ' failed:', tostring(answer))
    return nil, step == 'Encryption' and 'bad_response' or classify_io_error(answer)
  end
  return answer, err_key
end

---------------------------------------------------------------------------------------------------
-- Android 10+ clipboard reader (decision-7)
--
-- On Android 10+, ClipboardManager.getPrimaryClip() returns null to background services (including
-- AccessibilityService) unless one of SandFly's own windows currently holds input focus. When
-- sf.clipboard.get() returns nil/empty, we briefly attach a 1x1 transparent TYPE_ACCESSIBILITY_OVERLAY
-- View hidden from accessibility (so SandFly speaks nothing and focus stays undisturbed), wait for it
-- to get window focus, re-read sf.clipboard.get(), and remove the View immediately.
--
-- FLAG_ALT_FOCUSABLE_IM lets the View take window focus without becoming the on-screen keyboard's
-- target, so an open keyboard stays open.
--
-- Only the live clipboard is ever sent. SandFly's ClipboardHistory is no substitute when the read
-- fails: its newest entry can be an old text.

-- Returns the text, or nil and a TRANSLATIONS key: 'java_required' without the java permission,
-- 'clipboard_empty' only if the View had focus and there was no text, else 'clipboard_read_error'.
local function read_clipboard_via_overlay_focus()
  if type(java) ~= 'table' or type(java.import) ~= 'function' or type(java.new) ~= 'function' or type(java.proxy) ~= 'function' then
    return nil, 'java_required'
  end

  local View, PixelFormat, LayoutParams, service, wm, main_handler
  local setup_ok, setup_err = pcall(function()
    local SandFlyService = java.import('io.github.aaron_gh.sandfly.screenreader.SandFlyService')
    local Looper = java.import('android.os.Looper')
    local Handler = java.import('android.os.Handler')
    View = java.import('android.view.View')
    PixelFormat = java.import('android.graphics.PixelFormat')
    LayoutParams = java.import('android.view.WindowManager$LayoutParams')
    service = assert(SandFlyService:getInstance(), 'SandFlyService is not running')
    wm = assert(service:getSystemService('window'), 'WindowManager is not available')
    main_handler = java.new(Handler, Looper:getMainLooper())
  end)
  if not setup_ok then
    log_warn('Clipboard overlay setup failed:', tostring(setup_err))
    return nil, 'clipboard_read_error'
  end

  local function run_on_main_thread(fn)
    local post_ok, post_err = pcall(function()
      main_handler:post(java.proxy('java.lang.Runnable', { run = fn }))
    end)
    if not post_ok then
      log_warn('Clipboard overlay post failed:', tostring(post_err))
    end
    return post_ok
  end

  local started = now_ms()
  local function elapsed()
    return 'ms=' .. tostring(now_ms() - started)
  end

  local view = nil -- set on the main thread once the View is shown
  local add_done = false
  local cancelled = false

  local add_posted = run_on_main_thread(function()
    if not cancelled then
      local add_ok, add_err = pcall(function()
        local v = java.new(View, service)
        v:setAlpha(0.0)
        v:setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS or 4)
        local lp = java.new(LayoutParams)
        lp.type = LayoutParams.TYPE_ACCESSIBILITY_OVERLAY or 2032
        lp.format = PixelFormat.TRANSLUCENT or -3
        lp.width = 1
        lp.height = 1
        lp.flags = (LayoutParams.FLAG_NOT_TOUCHABLE or 0x00000010)
          | (LayoutParams.FLAG_NOT_TOUCH_MODAL or 0x00000020)
          | (LayoutParams.FLAG_ALT_FOCUSABLE_IM or 0x00020000)
        lp.softInputMode = LayoutParams.SOFT_INPUT_STATE_UNCHANGED or 1
        wm:addView(v, lp)
        view = v
      end)
      if add_ok then
        log_verbose('clipboard: overlay shown', elapsed())
      else
        log_warn('Clipboard overlay addView failed:', tostring(add_err))
      end
    end
    add_done = true
  end)
  if not add_posted then
    return nil, 'clipboard_read_error'
  end

  local deadline = started + OVERLAY_FOCUS_TIMEOUT_MS
  local text, read_err = nil, nil
  local focused = false
  local empty_polls = 0

  -- An empty read with focus is checked again even past the deadline, so that focus which came at
  -- the last moment still tells an empty clipboard from a failed read.
  while empty_polls > 0 or now_ms() < deadline do
    sf.sleep(OVERLAY_POLL_MS)

    if add_done and not view then
      break
    end

    if view then
      local focus_ok, has_focus = pcall(function()
        return view:hasWindowFocus()
      end)
      local was_focused = focused
      focused = focus_ok and has_focus == true
      if focused ~= was_focused then
        log_verbose(focused and 'clipboard: overlay got focus' or 'clipboard: overlay lost focus', elapsed())
      end

      local read_ok, value = pcall(sf.clipboard.get)
      if read_ok and type(value) == 'string' and value ~= '' then
        text = value
        break
      end
      read_err = not read_ok and value or nil

      empty_polls = focused and read_ok and empty_polls + 1 or 0
      if empty_polls >= OVERLAY_EMPTY_POLLS then
        break
      end
    end
  end
  cancelled = true

  local err_key = nil
  if text then
    log_verbose('clipboard: overlay read ok bytes=' .. tostring(#text), elapsed())
  elseif empty_polls >= OVERLAY_EMPTY_POLLS then
    err_key = 'clipboard_empty'
    log_verbose('clipboard: overlay had focus, clipboard is empty', elapsed())
  else
    err_key = 'clipboard_read_error'
    local reason = not view and 'overlay not shown' or read_err or 'overlay has no focus'
    log_warn('Clipboard read failed:', tostring(reason), elapsed())
  end

  -- Wait until the View is gone, so that the app has its focus back before the network exchange.
  if view then
    local removed = false
    local remove_posted = run_on_main_thread(function()
      local remove_ok, remove_err = pcall(function()
        wm:removeView(view)
      end)
      if remove_ok then
        log_verbose('clipboard: overlay removed', elapsed())
      else
        log_warn('Clipboard overlay removeView failed:', tostring(remove_err))
      end
      removed = true
    end)
    local cleanup_deadline = now_ms() + OVERLAY_CLEANUP_TIMEOUT_MS
    while remove_posted and not removed and now_ms() < cleanup_deadline do
      sf.sleep(15)
    end
  end

  return text, err_key
end

local function read_android_clipboard()
  local clip_ok, text = pcall(sf.clipboard.get)
  if not clip_ok then
    log_warn('Clipboard read failed:', tostring(text))
    return nil, is_permission_error(text) and 'clipboard_permission' or 'clipboard_read_error'
  end
  if type(text) == 'string' and text ~= '' then
    log_verbose('clipboard: direct read ok bytes=' .. tostring(#text))
    return text, nil
  end

  log_verbose('clipboard: direct read empty, trying overlay focus')
  return read_clipboard_via_overlay_focus()
end

---------------------------------------------------------------------------------------------------
-- Command handlers

local function handle_send_to_pc()
  local cfg, cfg_err = read_connection_config()
  if not cfg then
    log_verbose('send_to_pc: configuration incomplete (' .. tostring(cfg_err) .. ')')
    announce(cfg_err)
    return
  end

  log_verbose('send_to_pc: started target=' .. cfg.host .. ':' .. tostring(cfg.port))
  local text, clip_err = read_android_clipboard()
  if not text then
    log_verbose('send_to_pc: aborted (' .. tostring(clip_err) .. ')')
    announce(clip_err)
    return
  end

  local answer, err_key = exchange(cfg, { op = 'set', text = text })
  if not answer then
    log_verbose('send_to_pc: failed (' .. tostring(err_key) .. ', text_bytes=' .. tostring(#text) .. ')')
    announce(err_key)
    return
  end

  log_verbose('send_to_pc: completed ok sent_bytes=' .. tostring(#text))
  announce('sent')
end

-- Shared by get_from_pc and paste_from_pc: fetch the PC clipboard and put it on the phone clipboard.
-- Returns the text, or nil and a TRANSLATIONS key. `tag` is the command id used in log lines.
local function fetch_pc_clipboard_to_phone(tag)
  local cfg, cfg_err = read_connection_config()
  if not cfg then
    log_verbose(tag .. ': configuration incomplete (' .. tostring(cfg_err) .. ')')
    return nil, cfg_err
  end

  log_verbose(tag .. ': started target=' .. cfg.host .. ':' .. tostring(cfg.port))
  local answer, err_key = exchange(cfg, { op = 'get' })
  if not answer then
    log_verbose(tag .. ': failed (' .. tostring(err_key) .. ')')
    return nil, err_key
  end

  if type(answer.text) ~= 'string' or answer.text == '' then
    log_verbose(tag .. ': PC clipboard empty')
    return nil, 'pc_clipboard_empty'
  end

  local set_ok, set_err = pcall(sf.clipboard.set, answer.text)
  if not set_ok then
    log_warn('Clipboard write failed:', tostring(set_err))
    local err_str = tostring(set_err):lower()
    if err_str:find('permission', 1, true) then
      return nil, 'clipboard_permission'
    end
    return nil, 'clipboard_write_error'
  end

  return answer.text, nil
end

local function handle_get_from_pc()
  local text, err_key = fetch_pc_clipboard_to_phone('get_from_pc')
  if not text then
    announce(err_key)
    return
  end

  log_verbose('get_from_pc: completed ok received_bytes=' .. tostring(#text))
  announce('received')
end

-- Pastes into the input-focused element once, right after sf.clipboard.set (which is synchronous),
-- with no sf.sleep and no retries. The text stays on the phone clipboard whatever happens here.
local function handle_paste_from_pc()
  local text, err_key = fetch_pc_clipboard_to_phone('paste_from_pc')
  if not text then
    announce(err_key)
    return
  end

  local find_ok, field = pcall(function()
    return sf.screen.inputFocused()
  end)
  if not find_ok then
    log_warn('Input focus lookup failed:', tostring(field))
    if is_permission_error(field) then
      announce('screen_permission')
    else
      -- For example, SandFly's own screens refuse scripts the screen permission.
      announce('received_no_field')
    end
    return
  end

  if field == nil or field.editable ~= true then
    log_verbose('paste_from_pc: no editable input field (received_bytes=' .. tostring(#text) .. ')')
    announce('received_no_field')
    return
  end

  local paste_ok, pasted = pcall(function()
    return field:perform('paste')
  end)
  if not paste_ok then
    log_warn('Paste action failed:', tostring(pasted))
    if is_permission_error(pasted) then
      announce('actions_permission')
    else
      announce('received_paste_failed')
    end
    return
  end
  if pasted == false then
    log_verbose('paste_from_pc: paste action refused (received_bytes=' .. tostring(#text) .. ')')
    announce('received_paste_failed')
    return
  end

  log_verbose('paste_from_pc: completed ok pasted_bytes=' .. tostring(#text))
  announce('pasted')
end

local in_flight = false

local function run_exclusive(handler)
  if in_flight then
    announce('busy')
    return
  end
  in_flight = true
  local ok, err = pcall(handler)
  in_flight = false
  if not ok then
    log_warn('Unexpected command error:', tostring(err))
    announce('unreachable')
  end
end

sf.onCommand('send_to_pc', function()
  run_exclusive(handle_send_to_pc)
end)

sf.onCommand('get_from_pc', function()
  run_exclusive(handle_get_from_pc)
end)

sf.onCommand('paste_from_pc', function()
  run_exclusive(handle_paste_from_pc)
end)
