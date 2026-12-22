-- Behavioral tests for sandfly-plugin/flyclip.lua: the manifest, encryption, UTF-8 and emoji, spoken
-- messages in Ukrainian and English, the connection to the PC and everything that can go wrong with it.
--
-- The phone with SandFly is in sandfly.lua. Here are only the tests, an imaginary PC, and the failures
-- of the phone and the network.

local script_path = assert(arg[1], 'usage: lua plugin_test.lua <path/to/flyclip.lua>')
local here = arg[0]:match('^.*[/\\]') or ''
local sandfly = dofile(here .. 'sandfly.lua')
local crypto, json = sandfly.crypto, sandfly.json

local source = sandfly.read_file(script_path)

local function assert_eq(actual, expected, msg)
  if actual ~= expected then
    error(string.format('%s: got %q, want %q', msg or 'assert_eq', tostring(actual), tostring(expected)), 2)
  end
end

local function assert_true(cond, msg)
  if not cond then
    error(msg or 'expected true', 2)
  end
end

---------------------------------------------------------------------------------------------------
-- 1. Static manifest purity test (runs local manifest = { ... } in completely empty environment)

do
  local m = sandfly.manifest(source)
  assert_eq(m.id, 'flyclip', 'manifest.id')
  assert_eq(m.onDemand, true, 'manifest.onDemand')
  assert_eq(m.minApiVersion, 7, 'manifest.minApiVersion')
  assert_eq(m.testedApiVersion, 10, 'manifest.testedApiVersion')
  assert_eq(#m.permissions, 5, 'manifest.permissions count')
  local perms = {}
  for _, p in ipairs(m.permissions) do perms[p] = true end
  for _, want in ipairs({ 'clipboard', 'speech', 'java', 'screen', 'actions' }) do
    assert_true(perms[want], 'manifest.permissions missing ' .. want)
  end
  assert_eq(#m.settings, 3, 'manifest.settings count')
  assert_eq(#m.commands, 3, 'manifest.commands count')
  assert_eq(m.settings[1].default, '', 'clean default host must be empty')
  assert_eq(m.settings[2].default, 8765, 'clean default port')
  assert_eq(m.settings[3].default, '', 'clean default token must be empty')
  assert_eq(m.commands[1].id, 'send_to_pc', 'command 1 id')
  assert_eq(m.commands[1].overKeyboard, true, 'command 1 overKeyboard')
  assert_eq(m.commands[2].id, 'get_from_pc', 'command 2 id')
  assert_eq(m.commands[2].overKeyboard, true, 'command 2 overKeyboard')
  assert_eq(m.commands[3].id, 'paste_from_pc', 'command 3 id')
  assert_eq(m.commands[3].title, 'Paste from PC', 'command 3 title')
  assert_eq(m.commands[3].overKeyboard, true, 'command 3 overKeyboard')
end

---------------------------------------------------------------------------------------------------
-- The imaginary PC, the network and the failures

-- 12 bytes that no other frame in these tests has.
local nonces_made = 0
local function next_nonce()
  nonces_made = nonces_made + 1
  return ('>I12'):pack(nonces_made)
end

-- The PC's side of one connection, encrypted as in server/lan.go. It answers the ping with
-- opts.ping_answer and the request with opts.answer; both are '{"ok":true}' by default.
-- opts.on_answer(step, line, phone_line) may replace the encrypted answer, as someone on the network
-- could. If it returns nil, the connection closes without an answer.
local function connect_pc(opts, state)
  local key = crypto.sha256(opts.pc_token or state.settings.token)
  local aad = ''
  local answers = { opts.ping_answer or '{"ok":true}', opts.answer or '{"ok":true}' }

  local function answer(step, phone_line)
    local frame = assert(crypto.base64_decode(phone_line:match('^FC2:(.*)$')), 'the phone sent no frame')
    local request = crypto.gcm_open(key, frame:sub(1, 12), aad, frame:sub(13))
    if not request then
      return '{"ok":false,"error":"unauthorized"}'
    end
    state.requests[step] = request
    local nonce = opts.pc_nonces and opts.pc_nonces[step] or next_nonce()
    local line = 'FC2:' .. crypto.base64_encode(nonce .. crypto.gcm_seal(key, nonce, frame:sub(1, 12), answers[step]))
    aad = nonce
    return line
  end

  return function(phone_line)
    local step = #state.phone_lines + 1
    state.phone_lines[step] = phone_line
    local line = answer(step, phone_line)
    if opts.on_answer then
      line = opts.on_answer(step, line, phone_line)
    end
    state.pc_lines[step] = line
    return line
  end
end

-- The network between the phone and the PC, for sandfly.new_phone. opts may have:
--   connect_polls_needed                 the plugin is connected when it has asked so often, by default 2
--   connect_error, finish_connect_error, write_error, read_error  what Java raises
--   connect_hang, read_hang              nothing ever comes
--   answer_delay_ms                      how long the PC thinks before each answer
--   write_chunk_size, read_chunk_size    how many bytes go through at once
--   gaps                                 nothing goes through every other time
local function connect(opts, state)
  if opts.connect_error then
    error(opts.connect_error, 0)
  end
  local ask_pc = connect_pc(opts, state)
  local connect_polls = 0
  local outgoing = ''
  local incoming = ''
  local ready_at = 0
  local pc_closed = false
  local gap = false
  local connection = {}

  function connection.connected()
    if opts.finish_connect_error then
      error(opts.finish_connect_error, 0)
    end
    connect_polls = connect_polls + 1
    return not opts.connect_hang and connect_polls >= (opts.connect_polls_needed or 2)
  end

  function connection.send(bytes)
    if opts.write_error then
      error(opts.write_error, 0)
    end
    gap = not gap
    if opts.gaps and gap then
      return 0
    end
    local piece = bytes:sub(1, opts.write_chunk_size)
    outgoing = outgoing .. piece
    if outgoing:sub(-1) == '\n' then
      local line = ask_pc(outgoing:sub(1, -2))
      outgoing = ''
      incoming = line and line .. '\n' or ''
      pc_closed = line == nil or #state.pc_lines == 2
      ready_at = state.clock_ms + (opts.answer_delay_ms or 0)
    end
    return #piece
  end

  function connection.receive()
    if opts.read_error then
      error(opts.read_error, 0)
    end
    gap = not gap
    if opts.read_hang or state.clock_ms < ready_at or opts.gaps and gap then
      return ''
    end
    if incoming == '' and pc_closed then
      return nil
    end
    local size = opts.read_chunk_size or #incoming
    local piece = incoming:sub(1, size)
    incoming = incoming:sub(size + 1)
    return piece
  end

  function connection.close() end

  return connection
end

-- Puts `new` in the place of a function of the phone; it gets the old one as its first argument.
local function replace(object, name, new)
  local old = object[name]
  object[name] = function(...) return new(old, ...) end
end

local SANDFLY_SERVICE = 'io.github.aaron_gh.sandfly.screenreader.SandFlyService'
local NETWORK_FOREGROUND = 'io.github.aaron_gh.sandfly.screenreader.network.NetworkForeground'

-- Returns a phone with the plugin loaded, and with what the PC and the network saw in requests,
-- phone_lines and pc_lines. opts are those of sandfly.new_phone, connect_pc and connect, and:
--   host, port, token                    the settings
--   verbose_log                          switches the detailed log on or off
--   phone_nonces                         the random bytes for each frame of the phone
--   clipboard_get_error, focused_clipboard_get_error, clipboard_set_error, input_focused_error,
--   overlay_add_error                    what SandFly or Java raises
--   overlay_never_focuses, overlay_focus_ticks, overlay_unfocus_ticks  when the overlay has the focus
--   main_looper_busy_until               Android's main thread does nothing before this time
--   nf_acquire_delay_ms                  how long NetworkForeground.acquire takes
--   no_language, no_java, no_network_foreground, no_sandfly_service, unresolved  what is not there
--   on_sleep()                           is called every time the plugin sleeps
-- focused_field may also have perform_error and perform_result.
local function create_harness(opts)
  opts = opts or {}
  local state
  state = sandfly.new_phone({
    settings = {
      host = opts.host or '192.168.1.42',
      port = opts.port or 8765,
      token = opts.token or 'secret-token-123',
    },
    language = opts.language,
    locale = opts.locale,
    clipboard = opts.clipboard,
    background_clipboard_blocked = opts.background_clipboard_blocked,
    focused_field = opts.focused_field,
    random = function()
      return opts.phone_nonces and opts.phone_nonces[#state.phone_lines + 1] or next_nonce()
    end,
    connect = function() return connect(opts, state) end,
  })
  state.requests = {} -- what the PC got, decrypted
  state.phone_lines = {} -- what the phone sent and the PC answered, as seen on the network
  state.pc_lines = {}

  local function fail(object, name, message)
    if message then
      object[name] = function() error(message, 0) end
    end
  end
  fail(state.sf.clipboard, 'get', opts.clipboard_get_error)
  fail(state.sf.clipboard, 'set', opts.clipboard_set_error)
  fail(state.sf.screen, 'inputFocused', opts.input_focused_error)
  fail(state.window_manager, 'addView', opts.overlay_add_error)
  if opts.focused_clipboard_get_error then
    replace(state.sf.clipboard, 'get', function(get)
      if state.active_overlay and state.active_overlay:hasWindowFocus() then
        error(opts.focused_clipboard_get_error, 0)
      end
      return get()
    end)
  end

  function state.field_performs()
    if opts.focused_field.perform_error then
      error(opts.focused_field.perform_error, 0)
    end
    return opts.focused_field.perform_result ~= false
  end

  function state.overlay_gets_focus(ticks)
    return not opts.overlay_never_focuses and ticks >= (opts.overlay_focus_ticks or 1)
      and ticks < (opts.overlay_unfocus_ticks or math.huge)
  end

  replace(state, 'pump_main_looper', function(pump)
    if state.clock_ms >= (opts.main_looper_busy_until or 0) then
      pump()
    end
  end)

  if opts.on_sleep then
    replace(state.sf, 'sleep', function(sleep, ms)
      sleep(ms)
      opts.on_sleep()
    end)
  end

  function state.resolves() return not opts.unresolved end

  replace(state.classes[NETWORK_FOREGROUND], 'acquire', function(acquire)
    state.clock_ms = state.clock_ms + (opts.nf_acquire_delay_ms or 0)
    return acquire()
  end)
  if opts.no_network_foreground then
    state.classes[NETWORK_FOREGROUND] = false
  end
  if opts.no_sandfly_service then
    state.classes[SANDFLY_SERVICE].getInstance = function() return nil end
  end
  if opts.no_language then
    state.sf.language = nil
  end
  if opts.no_java then
    state.java = nil
  end

  local src_to_load = source
  if opts.verbose_log ~= nil then
    local replaced, count = src_to_load:gsub(
      'local VERBOSE_LOG = false %-%- flyclip:verbose%-log',
      'local VERBOSE_LOG = ' .. (opts.verbose_log and 'true' or 'false')
    )
    assert_eq(count, 1, 'expected exactly one flyclip:verbose-log marker')
    src_to_load = replaced
  end
  state.load(src_to_load)
  return state
end

---------------------------------------------------------------------------------------------------
-- 2. Happy path: send_to_pc with Cyrillic + Emoji + escapes + HyperOS delay + UK locale

do
  local payload_text = 'Привіт, світ! 🚀🇺🇦\n"quoted" \\ backslash'
  local st = create_harness({
    locale = 'uk-UA',
    host = '  http://192.168.1.50/  ',
    port = 8765,
    token = ' tok with spaces ',
    clipboard = payload_text,
    connect_polls_needed = 3,
    nf_acquire_delay_ms = 350,
    gaps = true,
    write_chunk_size = 50,
    read_chunk_size = 20,
  })
  st.commands.send_to_pc()

  assert_eq(st.last_host, '192.168.1.50', 'sanitized host')
  assert_eq(st.last_port, 8765, 'port')
  assert_eq(#st.requests, 2, 'a ping and the request; the PC has the token with its spaces')
  assert_eq(st.requests[1], '{"op":"ping"}', 'the ping goes first')
  local decoded = json.decode(st.requests[2])
  assert_eq(decoded.op, 'set', 'op=set')
  assert_eq(decoded.token, nil, 'the token is not sent')
  assert_eq(decoded.text, payload_text, 'UTF-8 + emoji preserved losslessly')
  assert_eq(st.messages[1], 'Надіслано на ПК', 'UK success message')
  assert_eq(st.opened_sockets, 1, 'socket opened')
  assert_eq(st.closed_sockets, 1, 'socket closed')
  assert_eq(st.nf_acquired, 1, 'NetworkForeground acquired')
  assert_eq(st.nf_released, 1, 'NetworkForeground released')
  assert_true(#st.sleeps >= 3, 'sf.sleep called for HyperOS yield + connect/read polling')
  assert_eq(st.input_focused_calls, 0, 'only paste_from_pc needs the text field')
end

---------------------------------------------------------------------------------------------------
-- 3. Happy path: get_from_pc with multi-chunk UTF-8 + emoji (EN fallback for unknown locale)

do
  local expected_text = 'З ПК на телефон 🎉🔥\r\nLine 2'
  local st = create_harness({
    locale = 'de-DE',
    answer = json.encode({ ok = true, text = expected_text }),
    gaps = true,
    read_chunk_size = 30,
  })
  st.commands.get_from_pc()

  assert_eq(st.clipboard, expected_text, 'clipboard updated with exact UTF-8 + emoji')
  assert_eq(#st.clipboard_set_calls, 1, 'clipboard.set called once')
  assert_eq(st.messages[1], 'Received from PC', 'fallback EN success message')
  assert_eq(st.closed_sockets, 1, 'socket closed')
  assert_eq(st.nf_released, 1, 'lease released')
  assert_eq(st.input_focused_calls, 0, 'only paste_from_pc needs the text field')
end

do
  -- SandFly's own language goes before the language of the phone; sf.language may be missing.
  local st = create_harness({ language = 'uk', locale = 'en-US', clipboard = 'ok' })
  st.commands.send_to_pc()
  assert_eq(st.messages[1], 'Надіслано на ПК', "SandFly's own language")
  local st2 = create_harness({ no_language = true, locale = 'uk-UA', clipboard = 'ok' })
  st2.commands.send_to_pc()
  assert_eq(st2.messages[1], 'Надіслано на ПК', 'no sf.language')
end

---------------------------------------------------------------------------------------------------
-- 4. Empty clipboard edge cases (never wipe opposite clipboard)

do
  local st = create_harness({ locale = 'uk', clipboard = '' })
  st.commands.send_to_pc()
  assert_eq(st.messages[1], 'Буфер обміну порожній', 'empty phone clipboard UK')
  assert_eq(st.opened_sockets, 0, 'must not connect when phone clipboard is empty')

  local st2 = create_harness({ locale = 'en-US', clipboard = 'keep-me', answer = '{"ok":true,"text":""}' })
  st2.commands.get_from_pc()
  assert_eq(st2.messages[1], 'PC clipboard is empty', 'empty PC clipboard EN')
  assert_eq(#st2.clipboard_set_calls, 0, 'must not overwrite Android clipboard when PC clipboard is empty')
  assert_eq(st2.clipboard, 'keep-me', 'Android clipboard untouched')
end

---------------------------------------------------------------------------------------------------
-- 5. Settings validation (missing host/token, invalid port)

do
  local st = create_harness({ locale = 'uk', host = '   ', token = 'abc' })
  st.commands.get_from_pc()
  assert_eq(st.messages[1], 'Вкажіть IP ПК і токен у налаштуваннях FlyClip', 'empty host UK')
  assert_eq(st.opened_sockets, 0, 'no socket on empty host')

  local st2 = create_harness({ locale = 'en', host = '192.168.1.10', token = '   ' })
  st2.commands.send_to_pc()
  assert_eq(st2.messages[1], 'Set PC IP and token in FlyClip settings', 'whitespace token EN')

  local st3 = create_harness({ locale = 'uk', port = 70000 })
  st3.commands.get_from_pc()
  assert_eq(st3.messages[1], 'Некоректний порт у налаштуваннях FlyClip', 'out of range port UK')

  local st4 = create_harness({ locale = 'en', port = 8765.5 })
  st4.commands.get_from_pc()
  assert_eq(st4.messages[1], 'Invalid port in FlyClip settings', 'fractional port EN')
end

---------------------------------------------------------------------------------------------------
-- 6. Everything that can go wrong with the PC's answers, client-side >1 MiB guard

do
  local function pc_says(line, step)
    return function(s, normal)
      if s == (step or 1) then
        return line
      end
      return normal
    end
  end
  local function plain_error(code)
    return '{"ok":false,"error":"' .. code .. '"}'
  end

  -- Real frames from an earlier exchange with the same token.
  local earlier = create_harness({ answer = '{"ok":true,"text":"an old text"}' })
  earlier.commands.get_from_pc()
  assert_eq(earlier.clipboard, 'an old text', 'the earlier exchange')

  local UNAUTHORIZED = { uk = 'Невірний токен доступу', en = 'Invalid access token' }
  local TOO_LARGE = { uk = 'Текст занадто великий', en = 'Text is too large' }
  local PC_CLIPBOARD = { uk = 'Помилка буфера обміну на ПК', en = 'PC clipboard error' }
  local BAD_RESPONSE = { uk = 'Некоректна відповідь сервера ПК', en = 'Invalid response from PC' }

  local cases = {
    { name = 'another token on the PC', want = UNAUTHORIZED, opts = { pc_token = 'secret-token-124' } },
    { name = 'too large for the PC, plain', want = TOO_LARGE, opts = { on_answer = pc_says(plain_error('payload_too_large'), 2) } },
    { name = 'too large for the PC', want = TOO_LARGE, opts = { answer = plain_error('payload_too_large') } },
    { name = 'clipboard error', want = PC_CLIPBOARD, opts = { answer = plain_error('clipboard_error') } },
    { name = 'bad request', want = BAD_RESPONSE, opts = { answer = plain_error('bad_request') } },
    { name = 'bad request, plain', want = BAD_RESPONSE, opts = { on_answer = pc_says(plain_error('bad_request')) } },
    { name = 'unknown error', want = BAD_RESPONSE, opts = { answer = plain_error('something_new') } },
    { name = 'unknown plain error', want = BAD_RESPONSE, opts = { on_answer = pc_says(plain_error('something_new')) } },
    { name = 'answer without ok', want = BAD_RESPONSE, opts = { answer = '{}' } },
    { name = 'answer is not an object', want = BAD_RESPONSE, opts = { answer = '"ok"' } },
    { name = 'encrypted garbage', want = BAD_RESPONSE, opts = { answer = 'not-json' } },
    { name = 'plain garbage', want = BAD_RESPONSE, opts = { on_answer = pc_says('not-json') } },
    { name = 'empty line', want = BAD_RESPONSE, opts = { on_answer = pc_says('') } },
    { name = 'no answer to the ping', want = BAD_RESPONSE, opts = { on_answer = pc_says(nil) } },
    { name = 'no answer to the request', want = BAD_RESPONSE, opts = { on_answer = pc_says(nil, 2) } },

    -- Someone on the network who does not know the token.
    { name = 'forged ping success', want = BAD_RESPONSE, opts = { on_answer = pc_says('{"ok":true}') } },
    { name = 'forged success', want = BAD_RESPONSE, opts = { on_answer = pc_says('{"ok":true,"text":"forged"}', 2) } },
    { name = 'forged clipboard error', want = PC_CLIPBOARD, opts = { on_answer = pc_says(plain_error('clipboard_error'), 2) } },
    { name = 'old answer to the ping', want = BAD_RESPONSE, opts = { on_answer = pc_says(earlier.pc_lines[1]) } },
    { name = 'old answer to the request', want = BAD_RESPONSE, opts = { on_answer = pc_says(earlier.pc_lines[2], 2) } },
    { name = "the phone's own ping", want = BAD_RESPONSE, opts = { on_answer = function(_, _, phone_line) return phone_line end } },
    {
      name = "the phone's own request",
      want = BAD_RESPONSE,
      opts = { on_answer = function(step, line, phone_line) return step == 2 and phone_line or line end },
    },
    {
      name = 'one character changed',
      want = BAD_RESPONSE,
      opts = {
        on_answer = function(step, line)
          return step == 1 and line or line:sub(1, 30) .. (line:sub(31, 31) == 'A' and 'B' or 'A') .. line:sub(32)
        end,
      },
    },
    { name = 'frame cut off', want = BAD_RESPONSE, opts = { on_answer = function(_, line) return line:sub(1, 24) end } },
    { name = 'frame without contents', want = BAD_RESPONSE, opts = { on_answer = pc_says('FC2:') } },
    { name = 'frame that is not Base64', want = BAD_RESPONSE, opts = { on_answer = pc_says('FC2:?') } },
    { name = 'endless answer', want = TOO_LARGE, opts = { on_answer = pc_says(('A'):rep(1398144 + 1)) } },
    { name = 'longest line, not a frame', want = BAD_RESPONSE, opts = { on_answer = pc_says(('A'):rep(1398144)) } },
  }
  for _, c in ipairs(cases) do
    for _, lang in ipairs({ 'uk', 'en' }) do
      for _, command in ipairs({ 'send_to_pc', 'get_from_pc' }) do
        local o = { locale = lang, clipboard = 'hello' }
        for k, v in pairs(c.opts) do o[k] = v end
        local st = create_harness(o)
        st.commands[command]()
        local label = c.name .. ' ' .. lang .. ' ' .. command
        assert_eq(st.messages[1], c.want[lang], 'spoken message: ' .. label)
        assert_eq(#st.messages, 1, 'speaks once: ' .. label)
        assert_eq(#st.clipboard_set_calls, 0, 'phone clipboard untouched: ' .. label)
        assert_eq(st.opened_sockets, 1, 'one connection: ' .. label)
        assert_eq(st.closed_sockets, 1, 'socket closed: ' .. label)
        assert_eq(st.nf_released, 1, 'lease released: ' .. label)
        -- Verify token & clipboard never leaked into logs
        for _, line in ipairs(st.logs) do
          assert_true(not line:find('secret-token-123', 1, true), 'token leaked in log')
          assert_true(not line:find('hello', 1, true), 'clipboard text leaked in log')
        end
      end
    end
  end

  -- 1 MiB counts for the whole JSON text. A larger one never leaves the phone.
  local longest = 1024 * 1024 - #'{"op":"set","text":""}'
  local big = create_harness({ locale = 'en', clipboard = string.rep('a', longest + 1) })
  big.commands.send_to_pc()
  assert_eq(big.messages[1], 'Text is too large', 'client-side 1 MiB guard')
  assert_eq(big.opened_sockets, 0, 'no socket opened for >1 MiB payload')
  local fits = create_harness({ locale = 'en', clipboard = string.rep('a', longest) })
  fits.commands.send_to_pc()
  assert_eq(fits.messages[1], 'Sent to PC', 'exactly 1 MiB')
  assert_eq(#fits.requests[2], 1024 * 1024, 'exactly 1 MiB on the PC')
end

do
  -- What anyone on the network sees: two frames each way and nothing readable in them.
  local secrets = { 'secret-token-123', 'phone text', 'PC text', '"op"', '"ok"' }
  local st = create_harness({ clipboard = 'phone text', answer = '{"ok":true,"text":"PC text"}' })
  st.commands.send_to_pc()
  local st2 = create_harness({ answer = '{"ok":true,"text":"PC text"}' })
  st2.commands.get_from_pc()
  assert_eq(st2.clipboard, 'PC text', 'text from the PC')
  for _, lines in ipairs({ st.phone_lines, st.pc_lines, st2.phone_lines, st2.pc_lines }) do
    assert_eq(#lines, 2, 'two lines each way')
    for _, line in ipairs(lines) do
      local frame = crypto.base64_decode(line:match('^FC2:(.+)$'))
      for _, secret in ipairs(secrets) do
        assert_true(not line:find(secret, 1, true) and not frame:find(secret, 1, true), secret .. ' is visible on the network')
      end
    end
  end
end

do
  -- The shared sample: with the same token and nonces the plugin must send exactly these lines, and
  -- it must read the PC's lines. server/lan_crypto_test.go does the same with the PC program.
  local vector = {}
  for line in io.lines(here .. 'exchange_vector.txt') do
    local key, value = line:match('^(%w+)=(.-)\r?$')
    if key then vector[key] = value end
  end
  local function from_hex(hex)
    return (hex:gsub('%x%x', function(byte) return string.char(tonumber(byte, 16)) end))
  end
  assert_eq(crypto.sha256(vector.token), from_hex(vector.key), 'sample: key')
  local st = create_harness({
    token = vector.token,
    phone_nonces = { from_hex(vector.nonce1), from_hex(vector.nonce3) },
    pc_nonces = { from_hex(vector.nonce2), from_hex(vector.nonce4) },
    ping_answer = vector.json2,
    answer = vector.json4,
  })
  st.commands.get_from_pc()
  assert_eq(st.phone_lines[1], vector.frame1, 'sample: ping')
  assert_eq(st.pc_lines[1], vector.frame2, 'sample: answer to the ping')
  assert_eq(st.phone_lines[2], vector.frame3, 'sample: request')
  assert_eq(st.pc_lines[2], vector.frame4, 'sample: answer to the request')
  assert_eq(st.requests[1], vector.json1, 'sample: ping text')
  assert_eq(st.requests[2], vector.json3, 'sample: request text')
  assert_eq(st.clipboard, 'Привіт, FlyClip! 🚀\nДругий рядок', 'sample: text on the phone')
end

---------------------------------------------------------------------------------------------------
-- 7. Network timeouts, unreachable/refused, missing NetworkForeground, missing permissions

do
  local st_to = create_harness({ locale = 'uk', connect_hang = true })
  st_to.commands.get_from_pc()
  assert_eq(st_to.messages[1], 'Час очікування підключення до ПК вичерпано', 'connect timeout UK')
  assert_eq(st_to.closed_sockets, 1, 'socket closed on timeout')
  assert_eq(st_to.nf_released, 1, 'lease released on timeout')

  local st_rd_to = create_harness({ locale = 'en', read_hang = true })
  st_rd_to.commands.get_from_pc()
  assert_eq(st_rd_to.messages[1], 'Connection to PC timed out', 'read timeout EN')
  assert_eq(st_rd_to.closed_sockets, 1, 'socket closed on read timeout')

  -- The ping and the request have 5 seconds each.
  local st_slow = create_harness({ locale = 'en', clipboard = 'ok', answer_delay_ms = 4500 })
  st_slow.commands.send_to_pc()
  assert_eq(st_slow.messages[1], 'Sent to PC', 'slow PC')
  local st_too_slow = create_harness({ locale = 'en', clipboard = 'ok', answer_delay_ms = 5100 })
  st_too_slow.commands.send_to_pc()
  assert_eq(st_too_slow.messages[1], 'Connection to PC timed out', 'too slow PC')

  for _, opt in ipairs({ 'connect_error', 'write_error', 'read_error' }) do
    local st = create_harness({ locale = 'en', clipboard = 'ok', [opt] = 'java.io.IOException: Broken pipe' })
    st.commands.send_to_pc()
    assert_eq(st.messages[1], 'Could not connect to PC', opt)
    assert_eq(st.closed_sockets, 1, 'socket closed on ' .. opt)
    assert_eq(st.nf_released, 1, 'lease released on ' .. opt)
  end

  local st_unres = create_harness({ locale = 'uk', unresolved = true })
  st_unres.commands.get_from_pc()
  assert_eq(st_unres.messages[1], 'Не вдалося підключитися до ПК', 'unresolved host UK')
  assert_eq(st_unres.nf_released, 1, 'lease released on unresolved')

  local st_refused = create_harness({ locale = 'en', finish_connect_error = 'java.net.ConnectException: Connection refused' })
  st_refused.commands.get_from_pc()
  assert_eq(st_refused.messages[1], 'Could not connect to PC', 'connection refused EN')
  assert_eq(st_refused.closed_sockets, 1, 'socket closed on refused')

  local st_no_nf = create_harness({ locale = 'en', no_network_foreground = true, clipboard = 'ok' })
  st_no_nf.commands.send_to_pc()
  assert_eq(st_no_nf.messages[1], 'Sent to PC', 'graceful fallback without NetworkForeground')

  local st_no_java = create_harness({ locale = 'uk', no_java = true, clipboard = 'ok' })
  st_no_java.commands.send_to_pc()
  assert_eq(st_no_java.messages[1], 'Плагіну FlyClip потрібен дозвіл java', 'missing java permission UK')

  local st_no_clip = create_harness({ locale = 'en', clipboard_get_error = 'This script needs the clipboard permission' })
  st_no_clip.commands.send_to_pc()
  assert_eq(st_no_clip.messages[1], 'FlyClip requires the clipboard permission', 'missing clipboard permission EN')
end

---------------------------------------------------------------------------------------------------
-- 8. Re-entrancy guard (second gesture while request is in flight)

do
  local triggered_reentry = false
  local st
  st = create_harness({
    locale = 'uk',
    clipboard = 'first',
    connect_polls_needed = 2,
    on_sleep = function()
      if not triggered_reentry then
        triggered_reentry = true
        st.commands.get_from_pc()
      end
    end,
  })
  st.commands.send_to_pc()
  assert_eq(st.messages[1], 'Обмін уже виконується', 're-entrancy busy message')
  assert_eq(st.messages[2], 'Надіслано на ПК', 'original command completes normally')
  assert_eq(st.opened_sockets, 1, 'only one socket opened')
end

---------------------------------------------------------------------------------------------------
-- 9. Large payload (256 KiB UTF-8) & chunked transfer

do
  local chunk_unit = 'Тест123🚀' -- 15 bytes UTF-8
  local large_text = string.rep(chunk_unit, 17000) -- ~255 KiB
  local st = create_harness({
    locale = 'en',
    clipboard = large_text,
    write_chunk_size = 16384,
  })
  st.commands.send_to_pc()
  assert_eq(st.messages[1], 'Sent to PC', '256 KiB payload sent')
  assert_eq(json.decode(st.requests[2]).text, large_text, '256 KiB UTF-8 + emoji exact match')

  local back = create_harness({
    locale = 'en',
    answer = json.encode({ ok = true, text = large_text }),
    read_chunk_size = 5000,
  })
  back.commands.get_from_pc()
  assert_eq(back.messages[1], 'Received from PC', '256 KiB payload received')
  assert_eq(back.clipboard, large_text, '256 KiB UTF-8 + emoji exact match on the phone')
end

---------------------------------------------------------------------------------------------------
-- 10. Android 10+ background clipboard block (sf.clipboard.get() is nil until SandFly overlay focuses)
--
-- However the read ends, the overlay is never changed once shown and is gone afterwards, and no
-- other Java class, such as SandFly's ClipboardHistory, is asked for the text. The phone checks this
-- after every command.

local function assert_nothing_sent(st, want, label)
  assert_eq(st.messages[1], want, 'spoken message: ' .. label)
  assert_eq(#st.messages, 1, 'speaks once: ' .. label)
  assert_eq(st.opened_sockets, 0, 'nothing may be sent to the PC: ' .. label)
end

-- Runs send_to_pc on Android 10+ in Ukrainian and in English; want = { uk = ..., en = ... }.
local function each_blocked_send(name, opts, want, check)
  for _, lang in ipairs({ 'uk', 'en' }) do
    local o = { locale = lang, background_clipboard_blocked = true }
    for k, v in pairs(opts) do o[k] = v end
    local st = create_harness(o)
    st.commands.send_to_pc()
    check(st, want[lang], name .. ' ' .. lang)
  end
end

local EMPTY = { uk = 'Буфер обміну порожній', en = 'Clipboard is empty' }
local READ_ERROR = { uk = 'Не вдалося прочитати буфер обміну', en = 'Could not read clipboard' }
local JAVA_REQUIRED = { uk = 'Плагіну FlyClip потрібен дозвіл java', en = 'FlyClip requires the java permission' }
-- The overlay is looked at every 25 ms for 450 ms, so this is the last look that waits for focus.
local LAST_FOCUS_TICK = 450 // 25

do
  local clip_text = 'Скопійовано у браузері Android 🚀🇺🇦'
  local function check_sent(st, want, label)
    assert_eq(st.messages[1], want, 'spoken message: ' .. label)
    assert_eq(st.overlay_added, 1, 'temporary focus overlay added once: ' .. label)
    -- FLAG_NOT_TOUCHABLE | FLAG_NOT_TOUCH_MODAL | FLAG_ALT_FOCUSABLE_IM and SOFT_INPUT_STATE_UNCHANGED:
    -- the overlay takes window focus and leaves an open on-screen keyboard alone.
    assert_eq(st.overlay_params.flags, 0x00020030, 'overlay flags: ' .. label)
    assert_eq(st.overlay_params.softInputMode, 1, 'overlay softInputMode: ' .. label)
    assert_eq(json.decode(st.requests[2]).text, clip_text, 'live clipboard sent: ' .. label)
  end
  local sent = { uk = 'Надіслано на ПК', en = 'Sent to PC' }
  each_blocked_send('focus', { clipboard = clip_text, overlay_focus_ticks = 2 }, sent, check_sent)
  each_blocked_send('late focus', { clipboard = clip_text, overlay_focus_ticks = LAST_FOCUS_TICK }, sent, check_sent)
end

do
  -- Focus and no text: the clipboard really is empty.
  each_blocked_send('empty text', { clipboard = '' }, EMPTY, assert_nothing_sent)
  each_blocked_send('no clip', {}, EMPTY, assert_nothing_sent)
  each_blocked_send('empty, late focus', { clipboard = '', overlay_focus_ticks = LAST_FOCUS_TICK }, EMPTY, assert_nothing_sent)
end

do
  -- The clipboard could not be read: nothing is sent, and it is not called empty.
  local cases = {
    { name = 'no focus', opts = { overlay_never_focuses = true } },
    { name = 'focus after 450 ms', opts = { overlay_focus_ticks = LAST_FOCUS_TICK + 1 } },
    { name = 'focus lost at once', opts = { clipboard = '', overlay_unfocus_ticks = 2 } },
    { name = 'overlay refused', opts = { overlay_add_error = 'android.view.WindowManager$BadTokenException' } },
    { name = 'no SandFly service', opts = { no_sandfly_service = true } },
    { name = 'read error with focus', opts = { focused_clipboard_get_error = 'java.lang.IllegalStateException: gone' } },
    { name = 'direct read error', opts = { clipboard_get_error = 'java.lang.IllegalStateException: gone' } },
  }
  for _, c in ipairs(cases) do
    c.opts.clipboard = c.opts.clipboard or 'copied in another app'
    each_blocked_send(c.name, c.opts, READ_ERROR, assert_nothing_sent)
  end

  -- SandFly's main thread is busy for longer than the plugin waits: the overlay must not show up later.
  local st = create_harness({
    locale = 'uk',
    clipboard = 'copied in another app',
    background_clipboard_blocked = true,
    main_looper_busy_until = 60000,
  })
  st.commands.send_to_pc()
  assert_nothing_sent(st, READ_ERROR.uk, 'main thread busy')
  st.clock_ms = 60000
  st.pump_main_looper()
  assert_eq(st.overlay_added, 0, 'overlay must not be added after the command has ended')
end

do
  -- Without the java permission there is no overlay, so an unread clipboard is not called empty either.
  each_blocked_send('no java', { no_java = true, clipboard = 'copied in another app' }, JAVA_REQUIRED, assert_nothing_sent)
  each_blocked_send('no java, empty', { no_java = true, clipboard = '' }, JAVA_REQUIRED, assert_nothing_sent)
end

---------------------------------------------------------------------------------------------------
-- 11. Verbose diagnostic logging (VERBOSE_LOG = false vs true) and strict privacy guarantee

do
  local secret_token = 'SECRET-LUA-TOKEN-994411'
  local secret_android_clip = 'SECRET-ANDROID-CLIPBOARD-OTP-552211'
  local secret_pc_clip = 'SECRET-PC-CLIPBOARD-PASSWORD-887766'

  -- Default template (VERBOSE_LOG = false): zero info logs during normal operation.
  local st_quiet = create_harness({
    token = secret_token,
    clipboard = secret_android_clip,
  })
  st_quiet.commands.send_to_pc()
  assert_eq(#st_quiet.info_logs, 0, 'verbose=false must not emit info logs')

  -- Personalized with VERBOSE_LOG = true: emits diagnostic steps with byte sizes, never secrets.
  local st_send = create_harness({
    verbose_log = true,
    host = '192.168.1.77',
    port = 8765,
    token = secret_token,
    clipboard = secret_android_clip,
    background_clipboard_blocked = true,
    overlay_focus_ticks = 1,
  })
  st_send.commands.send_to_pc()
  assert_eq(st_send.messages[1], 'Sent to PC', 'verbose send_to_pc succeeds')
  assert_true(#st_send.info_logs >= 4, 'verbose send_to_pc must log diagnostic steps')

  local send_joined = table.concat(st_send.info_logs, '\n') .. '\n' .. table.concat(st_send.logs, '\n')
  assert_true(send_joined:find('send_to_pc: started target=192.168.1.77:8765', 1, true) ~= nil, 'logs target address')
  assert_true(send_joined:find('overlay read ok bytes=' .. tostring(#secret_android_clip), 1, true) ~= nil, 'logs read byte size')
  assert_true(send_joined:find('completed ok sent_bytes=' .. tostring(#secret_android_clip), 1, true) ~= nil, 'logs sent byte size')
  assert_true(send_joined:find(secret_token, 1, true) == nil, 'PRIVACY: token must never appear in plugin logs')
  assert_true(send_joined:find(secret_android_clip, 1, true) == nil, 'PRIVACY: sent clipboard text must never appear in plugin logs')

  local st_get = create_harness({
    verbose_log = true,
    host = '192.168.1.77',
    port = 8765,
    token = secret_token,
    answer = json.encode({ ok = true, text = secret_pc_clip }),
  })
  st_get.commands.get_from_pc()
  assert_eq(st_get.messages[1], 'Received from PC', 'verbose get_from_pc succeeds')

  local get_joined = table.concat(st_get.info_logs, '\n') .. '\n' .. table.concat(st_get.logs, '\n')
  assert_true(get_joined:find('completed ok received_bytes=' .. tostring(#secret_pc_clip), 1, true) ~= nil, 'logs received byte size')
  assert_true(get_joined:find(secret_token, 1, true) == nil, 'PRIVACY: token must never appear in get_from_pc logs')
  assert_true(get_joined:find(secret_pc_clip, 1, true) == nil, 'PRIVACY: received clipboard text must never appear in get_from_pc logs')
end

do
  -- The steps of reading the clipboard, in order: was the overlay shown, when did focus and the text
  -- come, how did it end. A failed read is a warning, so it is logged without VERBOSE_LOG too.
  local secret = 'SECRET-OVERLAY-TEXT-7788'
  local cases = {
    {
      name = 'text',
      opts = { overlay_focus_ticks = 3 },
      info = {
        'clipboard: direct read empty, trying overlay focus',
        'clipboard: overlay shown ms=25',
        'clipboard: overlay got focus ms=75',
        'clipboard: overlay read ok bytes=' .. #secret .. ' ms=75',
        'clipboard: overlay removed ms=90',
      },
      warn = {},
    },
    {
      name = 'empty',
      opts = { clipboard = '' },
      info = {
        'clipboard: direct read empty, trying overlay focus',
        'clipboard: overlay shown ms=25',
        'clipboard: overlay got focus ms=25',
        'clipboard: overlay had focus, clipboard is empty ms=50',
        'clipboard: overlay removed ms=65',
      },
      warn = {},
    },
    {
      name = 'no focus',
      opts = { overlay_never_focuses = true },
      info = {
        'clipboard: direct read empty, trying overlay focus',
        'clipboard: overlay shown ms=25',
        'clipboard: overlay removed ms=465',
      },
      warn = { 'Clipboard read failed: overlay has no focus ms=450' },
    },
    {
      name = 'focus lost',
      opts = { clipboard = '', overlay_unfocus_ticks = 2 },
      info = {
        'clipboard: direct read empty, trying overlay focus',
        'clipboard: overlay shown ms=25',
        'clipboard: overlay got focus ms=25',
        'clipboard: overlay lost focus ms=50',
        'clipboard: overlay removed ms=465',
      },
      warn = { 'Clipboard read failed: overlay has no focus ms=450' },
    },
    {
      name = 'not shown',
      opts = { overlay_add_error = 'BadTokenException' },
      info = { 'clipboard: direct read empty, trying overlay focus' },
      warn = {
        'Clipboard overlay addView failed: BadTokenException',
        'Clipboard read failed: overlay not shown ms=25',
      },
    },
  }

  local function clipboard_lines(lines)
    local out = {}
    for _, line in ipairs(lines) do
      if line:lower():find('^clipboard') then
        out[#out + 1] = line
      end
    end
    return table.concat(out, '\n')
  end

  for _, c in ipairs(cases) do
    for _, verbose in ipairs({ true, false }) do
      local o = { verbose_log = verbose, clipboard = secret, background_clipboard_blocked = true }
      for k, v in pairs(c.opts) do o[k] = v end
      local st = create_harness(o)
      st.commands.send_to_pc()
      local label = c.name .. ' verbose=' .. tostring(verbose)
      assert_eq(clipboard_lines(st.info_logs), verbose and table.concat(c.info, '\n') or '', 'clipboard steps: ' .. label)
      assert_eq(clipboard_lines(st.logs), table.concat(c.warn, '\n'), 'clipboard warnings: ' .. label)
      local all = table.concat(st.info_logs, '\n') .. '\n' .. table.concat(st.logs, '\n')
      assert_true(all:find(secret, 1, true) == nil, 'PRIVACY: clipboard text must never appear in logs: ' .. label)
    end
  end
end

---------------------------------------------------------------------------------------------------
-- 12. paste_from_pc: fetch PC clipboard, set phone clipboard, paste once into the input-focused field

local function pc_text_answer(text)
  return json.encode({ ok = true, text = text })
end

do
  -- Success (UK and EN): text on the phone clipboard, exactly one perform('paste'), no sf.sleep after set.
  local pc_text = 'Текст із ПК для вставки 🚀\nрядок 2'
  for _, c in ipairs({ { locale = 'uk-UA', want = 'Вставлено з ПК' }, { locale = 'en-US', want = 'Pasted from PC' } }) do
    local st = create_harness({
      locale = c.locale,
      clipboard = 'old phone text',
      answer = pc_text_answer(pc_text),
      focused_field = { editable = true },
    })
    st.commands.paste_from_pc()
    assert_eq(st.messages[1], c.want, 'paste success message ' .. c.locale)
    assert_eq(#st.messages, 1, 'paste success speaks once ' .. c.locale)
    assert_eq(st.clipboard, pc_text, 'paste success: PC text on phone clipboard ' .. c.locale)
    assert_eq(#st.clipboard_set_calls, 1, 'paste success: clipboard.set once ' .. c.locale)
    assert_eq(st.input_focused_calls, 1, 'paste success: inputFocused once ' .. c.locale)
    assert_eq(#st.perform_calls, 1, 'paste success: perform called exactly once ' .. c.locale)
    assert_eq(st.perform_calls[1].action, 'paste', 'paste success: perform action ' .. c.locale)
    assert_true(st.perform_calls[1].args == nil, 'paste success: perform without args ' .. c.locale)
    assert_eq(st.perform_calls[1].clipboard, pc_text, 'paste success: clipboard set before paste ' .. c.locale)
    assert_eq(st.perform_calls[1].sleeps_before, st.sleeps_at_clipboard_set,
      'paste success: no sf.sleep between clipboard.set and paste ' .. c.locale)
    assert_eq(#st.sleeps, st.sleeps_at_clipboard_set, 'paste success: no sf.sleep after clipboard.set ' .. c.locale)
    assert_eq(st.closed_sockets, 1, 'paste success: socket closed ' .. c.locale)
    assert_eq(st.nf_released, 1, 'paste success: lease released ' .. c.locale)
    assert_eq(st.requests[2], '{"op":"get"}', 'paste_from_pc sends op=get ' .. c.locale)
  end
end

do
  -- No input-focused element, a non-editable one, or a non-permission inputFocused error: text kept, no paste.
  local cases = {
    { name = 'no field', opts = {} },
    { name = 'not editable', opts = { focused_field = { editable = false } } },
    { name = 'editable missing', opts = { focused_field = {} } },
    { name = 'SandFly own screen', opts = { input_focused_error = "Scripts can't use screen on SandFly's own screens" } },
  }
  for _, c in ipairs(cases) do
    for _, l in ipairs({ { locale = 'uk', want = 'Отримано з ПК, поля введення немає' },
                         { locale = 'en', want = 'Received from PC, no text field' } }) do
      local o = { locale = l.locale, clipboard = 'old', answer = pc_text_answer('from pc') }
      for k, v in pairs(c.opts) do o[k] = v end
      local st = create_harness(o)
      st.commands.paste_from_pc()
      local label = c.name .. ' ' .. l.locale
      assert_eq(st.messages[1], l.want, 'no field message: ' .. label)
      assert_eq(st.clipboard, 'from pc', 'no field: text on phone clipboard: ' .. label)
      assert_eq(#st.perform_calls, 0, 'no field: perform must not be called: ' .. label)
    end
  end
end

do
  -- screen or actions permission switched off: text kept, named permission spoken.
  local cases = {
    {
      name = 'screen',
      opts = { input_focused_error = 'This script needs the screen permission. Allow it in the script settings.' },
      uk = 'Плагіну FlyClip потрібен дозвіл screen',
      en = 'FlyClip requires the screen permission',
      performs = 0,
    },
    {
      name = 'actions',
      opts = { focused_field = { editable = true, perform_error = 'This script needs the actions permission. Allow it in the script settings.' } },
      uk = 'Плагіну FlyClip потрібен дозвіл actions',
      en = 'FlyClip requires the actions permission',
      performs = 1,
    },
  }
  for _, c in ipairs(cases) do
    for _, l in ipairs({ { locale = 'uk', want = c.uk }, { locale = 'en', want = c.en } }) do
      local o = { locale = l.locale, clipboard = 'old', answer = pc_text_answer('from pc') }
      for k, v in pairs(c.opts) do o[k] = v end
      local st = create_harness(o)
      st.commands.paste_from_pc()
      local label = c.name .. ' ' .. l.locale
      assert_eq(st.messages[1], l.want, 'permission message: ' .. label)
      assert_eq(st.clipboard, 'from pc', 'permission: text on phone clipboard: ' .. label)
      assert_eq(#st.perform_calls, c.performs, 'permission: perform call count: ' .. label)
    end
  end
end

do
  -- Paste fails (non-permission error, or perform returns false): text kept, one attempt only.
  local cases = {
    { name = 'perform error', field = { editable = true, perform_error = 'java.lang.IllegalStateException: read-only' } },
    { name = 'perform false', field = { editable = true, perform_result = false } },
  }
  for _, c in ipairs(cases) do
    for _, l in ipairs({ { locale = 'uk', want = 'Отримано з ПК, але вставити не вдалося' },
                         { locale = 'en', want = 'Received from PC, but could not paste' } }) do
      local st = create_harness({
        locale = l.locale,
        clipboard = 'old',
        answer = pc_text_answer('from pc'),
        focused_field = c.field,
      })
      st.commands.paste_from_pc()
      local label = c.name .. ' ' .. l.locale
      assert_eq(st.messages[1], l.want, 'paste failed message: ' .. label)
      assert_eq(st.clipboard, 'from pc', 'paste failed: text on phone clipboard: ' .. label)
      assert_eq(#st.perform_calls, 1, 'paste failed: exactly one attempt: ' .. label)
      assert_eq(#st.sleeps, st.sleeps_at_clipboard_set, 'paste failed: no sf.sleep or retry: ' .. label)
    end
  end
end

do
  -- Same messages as get_from_pc for empty PC clipboard, token, network and server errors; no paste attempted.
  local cases = {
    { opts = { answer = '{"ok":true,"text":""}' }, uk = 'Буфер ПК порожній', en = 'PC clipboard is empty' },
    { opts = { pc_token = 'another token' }, uk = 'Невірний токен доступу', en = 'Invalid access token' },
    { opts = { answer = '{"ok":false,"error":"clipboard_error"}' }, uk = 'Помилка буфера обміну на ПК', en = 'PC clipboard error' },
    { opts = { answer = 'not-json' }, uk = 'Некоректна відповідь сервера ПК', en = 'Invalid response from PC' },
    { opts = { finish_connect_error = 'java.net.ConnectException: Connection refused' }, uk = 'Не вдалося підключитися до ПК', en = 'Could not connect to PC' },
    { opts = { connect_hang = true }, uk = 'Час очікування підключення до ПК вичерпано', en = 'Connection to PC timed out' },
    { opts = { host = '   ' }, uk = 'Вкажіть IP ПК і токен у налаштуваннях FlyClip', en = 'Set PC IP and token in FlyClip settings' },
    { opts = { no_java = true }, uk = 'Плагіну FlyClip потрібен дозвіл java', en = 'FlyClip requires the java permission' },
    { opts = { clipboard_set_error = 'This script needs the clipboard permission', answer = pc_text_answer('from pc') }, uk = 'Плагіну FlyClip потрібен дозвіл clipboard', en = 'FlyClip requires the clipboard permission' },
  }
  for idx, c in ipairs(cases) do
    for _, l in ipairs({ { locale = 'uk', want = c.uk }, { locale = 'en', want = c.en } }) do
      local function run(cmd)
        local o = { locale = l.locale, clipboard = 'keep-me', focused_field = { editable = true } }
        for k, v in pairs(c.opts) do o[k] = v end
        local st = create_harness(o)
        st.commands[cmd]()
        return st
      end
      local label = '#' .. idx .. ' ' .. l.locale
      local get_st = run('get_from_pc')
      local paste_st = run('paste_from_pc')
      assert_eq(get_st.messages[1], l.want, 'get_from_pc error message ' .. label)
      assert_eq(paste_st.messages[1], get_st.messages[1], 'paste_from_pc error matches get_from_pc ' .. label)
      assert_eq(#paste_st.messages, 1, 'paste_from_pc error speaks once ' .. label)
      assert_eq(paste_st.clipboard, 'keep-me', 'paste_from_pc error: phone clipboard untouched ' .. label)
      assert_eq(paste_st.input_focused_calls, 0, 'paste_from_pc error: no field lookup ' .. label)
      assert_eq(#paste_st.perform_calls, 0, 'paste_from_pc error: no paste ' .. label)
    end
  end
end

do
  -- Re-entrancy: a second gesture while paste_from_pc is in flight is refused with "busy".
  for _, l in ipairs({ { locale = 'uk', busy = 'Обмін уже виконується', done = 'Вставлено з ПК' },
                       { locale = 'en', busy = 'Sync already in progress', done = 'Pasted from PC' } }) do
    local triggered = false
    local st
    st = create_harness({
      locale = l.locale,
      answer = pc_text_answer('from pc'),
      focused_field = { editable = true },
      on_sleep = function()
        if not triggered then
          triggered = true
          st.commands.paste_from_pc()
        end
      end,
    })
    st.commands.paste_from_pc()
    assert_eq(st.messages[1], l.busy, 'paste re-entrancy busy ' .. l.locale)
    assert_eq(st.messages[2], l.done, 'paste original completes ' .. l.locale)
    assert_eq(st.opened_sockets, 1, 'paste re-entrancy: one socket ' .. l.locale)
    assert_eq(#st.perform_calls, 1, 'paste re-entrancy: one paste ' .. l.locale)
  end
end

do
  -- Verbose logs for paste_from_pc carry byte sizes only, never the token or the text.
  local secret_token = 'SECRET-PASTE-TOKEN-1122'
  local secret_text = 'SECRET-PASTE-TEXT-3344'
  local st = create_harness({
    verbose_log = true,
    token = secret_token,
    answer = pc_text_answer(secret_text),
    focused_field = { editable = true },
  })
  st.commands.paste_from_pc()
  assert_eq(st.messages[1], 'Pasted from PC', 'verbose paste_from_pc succeeds')
  local joined = table.concat(st.info_logs, '\n') .. '\n' .. table.concat(st.logs, '\n')
  assert_true(joined:find('paste_from_pc: started target=', 1, true) ~= nil, 'paste logs start')
  assert_true(joined:find('paste_from_pc: completed ok pasted_bytes=' .. tostring(#secret_text), 1, true) ~= nil, 'paste logs size')
  assert_true(joined:find(secret_token, 1, true) == nil, 'PRIVACY: token must never appear in paste_from_pc logs')
  assert_true(joined:find(secret_text, 1, true) == nil, 'PRIVACY: text must never appear in paste_from_pc logs')

  local st_quiet = create_harness({
    answer = pc_text_answer(secret_text),
    focused_field = { editable = false },
  })
  st_quiet.commands.paste_from_pc()
  assert_eq(#st_quiet.info_logs, 0, 'verbose=false paste_from_pc must not emit info logs')
end

print('OK: all flyclip.lua behavioral tests passed')
