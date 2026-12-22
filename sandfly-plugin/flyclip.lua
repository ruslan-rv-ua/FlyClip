-- FlyClip plugin for SandFly screen reader (https://github.com/ruslan-rv-ua/FlyClip)
-- Clean template with empty default host and token.
-- When downloaded from FlyClip Web UI or Wi-Fi pairing, defaults and manifest labels
-- can be personalized via the trailing `-- flyclip:...` markers inside `manifest`.

local manifest = {
  id = 'flyclip',
  name = 'FlyClip',
  version = '0.1.0',
  author = 'ruslan-rv-ua',
  homepage = 'https://github.com/ruslan-rv-ua/FlyClip',
  description = 'Sync plain-text clipboard with a Windows PC over your local network.', -- flyclip:i18n-description
  minApiVersion = 7,
  testedApiVersion = 10,
  onDemand = true,
  -- clipboard: sf.clipboard.get/set. speech: sf.message. java: non-blocking LAN TCP socket.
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

local TIMEOUT_MS = 5000
local POLL_INTERVAL_MS = 25
local MAX_FRAME_BYTES = 1024 * 1024 -- 1 MiB, matches FlyClip Go server
local READ_BUFFER_BYTES = 4096
local FALLBACK_LOCALE = 'en'
local VERBOSE_LOG = false -- flyclip:verbose-log

local OVERLAY_FOCUS_TIMEOUT_MS = 450
local OVERLAY_ALT_IM_FALLBACK_MS = 150
local OVERLAY_POLL_MS = 25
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

---------------------------------------------------------------------------------------------------
-- Pure-Lua 5.4 Base64 (keeps Lua <-> Java boundary strictly ASCII so UTF-8/emoji survive LuaJava)

local B64_ALPHABET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/'
local B64_ENC = {}
local B64_DEC = {}
for i = 1, 64 do
  local ch = B64_ALPHABET:sub(i, i)
  B64_ENC[i - 1] = ch
  B64_DEC[ch:byte()] = i - 1
end

local function base64_encode(data)
  local len = #data
  if len == 0 then
    return ''
  end
  local out = {}
  local k = 0
  local i = 1
  local full_end = len - (len % 3)
  while i <= full_end do
    local b1, b2, b3 = data:byte(i, i + 2)
    local n = (b1 << 16) | (b2 << 8) | b3
    k = k + 1
    out[k] = B64_ENC[(n >> 18) & 63]
      .. B64_ENC[(n >> 12) & 63]
      .. B64_ENC[(n >> 6) & 63]
      .. B64_ENC[n & 63]
    i = i + 3
  end
  local rem = len - full_end
  if rem == 1 then
    local b1 = data:byte(i)
    local n = b1 << 16
    k = k + 1
    out[k] = B64_ENC[(n >> 18) & 63] .. B64_ENC[(n >> 12) & 63] .. '=='
  elseif rem == 2 then
    local b1, b2 = data:byte(i, i + 1)
    local n = (b1 << 16) | (b2 << 8)
    k = k + 1
    out[k] = B64_ENC[(n >> 18) & 63]
      .. B64_ENC[(n >> 12) & 63]
      .. B64_ENC[(n >> 6) & 63]
      .. '='
  end
  return table.concat(out)
end

local function base64_decode(str)
  if type(str) ~= 'string' or str == '' then
    return ''
  end
  local out = {}
  local k = 0
  local buf = 0
  local bits = 0
  local b1, b2 = nil, nil
  for i = 1, #str do
    local c = str:byte(i)
    if c == 61 then -- '='
      break
    end
    local val = B64_DEC[c]
    if val then
      buf = (buf << 6) | val
      bits = bits + 6
      if bits >= 8 then
        bits = bits - 8
        local byte_val = (buf >> bits) & 255
        buf = buf & ((1 << bits) - 1)
        if not b1 then
          b1 = byte_val
        elseif not b2 then
          b2 = byte_val
        else
          k = k + 1
          out[k] = string.char(b1, b2, byte_val)
          b1, b2 = nil, nil
        end
      end
    end
  end
  if b1 and b2 then
    k = k + 1
    out[k] = string.char(b1, b2)
  elseif b1 then
    k = k + 1
    out[k] = string.char(b1)
  end
  return table.concat(out)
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
-- NDJSON framing seam (isolated for future AES-256-GCM framing in v0.2 / TASK-19)

local function encode_frame(payload)
  local ok, encoded = pcall(json.encode, payload)
  if not ok or type(encoded) ~= 'string' then
    return nil, 'bad_response'
  end
  if #encoded > MAX_FRAME_BYTES then
    return nil, 'payload_too_large'
  end
  return encoded .. '\n', nil
end

local function decode_frame(raw_line)
  if type(raw_line) ~= 'string' then
    return nil, 'bad_response'
  end
  local line = raw_line:gsub('\r?\n.*$', '')
  if line:match('^%s*$') then
    return nil, 'bad_response'
  end
  local ok, decoded = pcall(json.decode, line)
  if not ok or type(decoded) ~= 'table' then
    return nil, 'bad_response'
  end
  return decoded, nil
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

local function tcp_exchange(host, port, frame_bytes)
  if type(java) ~= 'table' or type(java.import) ~= 'function' or type(java.new) ~= 'function' then
    return nil, 'java_required'
  end

  local ok_imp, SocketChannel, InetSocketAddress, ByteBuffer, Base64 = pcall(function()
    return java.import('java.nio.channels.SocketChannel'),
      java.import('java.net.InetSocketAddress'),
      java.import('java.nio.ByteBuffer'),
      java.import('android.util.Base64')
  end)
  if not ok_imp then
    log_warn('Java import failed:', tostring(SocketChannel))
    return nil, 'java_required'
  end

  local lease = acquire_network_foreground()
  local channel = nil

  local function finish(result, err_key)
    if channel then
      pcall(function()
        channel:close()
      end)
    end
    release_network_foreground(lease)
    return result, err_key
  end

  local deadline = now_ms() + TIMEOUT_MS
  local function is_timed_out()
    return now_ms() >= deadline
  end

  -- 1. Resolve address & open non-blocking SocketChannel.
  log_verbose('tcp: connecting to', host .. ':' .. tostring(port), 'request_bytes=' .. tostring(#frame_bytes))
  local addr_ok, addr = pcall(java.new, InetSocketAddress, host, port)
  if not addr_ok or not addr then
    log_warn('Address resolution failed:', tostring(addr))
    return finish(nil, classify_io_error(addr))
  end
  local unres_ok, unresolved = pcall(function()
    return addr:isUnresolved()
  end)
  if unres_ok and unresolved then
    log_warn('Host unresolved:', host)
    return finish(nil, 'unreachable')
  end

  local open_ok, ch_or_err = pcall(function()
    local ch = SocketChannel:open()
    ch:configureBlocking(false)
    ch:connect(addr)
    return ch
  end)
  if not open_ok or not ch_or_err then
    log_warn('Socket open/connect failed:', tostring(ch_or_err))
    return finish(nil, classify_io_error(ch_or_err))
  end
  channel = ch_or_err

  -- 2. Wait for non-blocking TCP handshake without holding the Lua thread.
  while true do
    local fin_ok, connected = pcall(function()
      return channel:finishConnect()
    end)
    if not fin_ok then
      log_warn('TCP connect failed:', tostring(connected))
      return finish(nil, classify_io_error(connected))
    end
    if connected then
      log_verbose('tcp: connected to', host .. ':' .. tostring(port))
      break
    end
    if is_timed_out() then
      log_warn('TCP connect timed out')
      return finish(nil, 'timeout')
    end
    sf.sleep(POLL_INTERVAL_MS)
  end

  -- 3. Encode frame as ASCII Base64 -> Java byte[] -> ByteBuffer and write non-blockingly.
  local b64_req = base64_encode(frame_bytes)
  local wbuf_ok, write_buf = pcall(function()
    local raw_bytes = Base64:decode(b64_req, Base64.DEFAULT)
    return ByteBuffer:wrap(raw_bytes)
  end)
  if not wbuf_ok or not write_buf then
    log_warn('Failed to prepare request buffer:', tostring(write_buf))
    return finish(nil, 'bad_response')
  end

  while true do
    local rem_ok, has_rem = pcall(function()
      return write_buf:hasRemaining()
    end)
    if not rem_ok then
      log_warn('Write buffer check failed:', tostring(has_rem))
      return finish(nil, classify_io_error(has_rem))
    end
    if not has_rem then
      break
    end
    local wr_ok, written = pcall(function()
      return channel:write(write_buf)
    end)
    if not wr_ok then
      log_warn('TCP write failed:', tostring(written))
      return finish(nil, classify_io_error(written))
    end
    if written == 0 then
      if is_timed_out() then
        log_warn('TCP write timed out')
        return finish(nil, 'timeout')
      end
      sf.sleep(POLL_INTERVAL_MS)
    end
  end

  -- 4. Read single NDJSON response line non-blockingly up to '\n', EOF, or MAX_FRAME_BYTES.
  local rbuf_ok, read_buf = pcall(function()
    return ByteBuffer:allocate(READ_BUFFER_BYTES)
  end)
  if not rbuf_ok or not read_buf then
    log_warn('Failed to allocate read buffer:', tostring(read_buf))
    return finish(nil, 'bad_response')
  end

  local chunks = {}
  local total_bytes = 0
  local max_read = MAX_FRAME_BYTES + 2

  while true do
    local rd_ok, n = pcall(function()
      read_buf:clear()
      return channel:read(read_buf)
    end)
    if not rd_ok then
      log_warn('TCP read failed:', tostring(n))
      return finish(nil, classify_io_error(n))
    end

    if n == -1 then
      break
    elseif n > 0 then
      local dec_ok, b64_chunk = pcall(function()
        return Base64:encodeToString(read_buf:array(), read_buf:arrayOffset(), n, Base64.NO_WRAP)
      end)
      if not dec_ok or type(b64_chunk) ~= 'string' then
        log_warn('Failed to encode response chunk:', tostring(b64_chunk))
        return finish(nil, 'bad_response')
      end
      local chunk = base64_decode(b64_chunk)
      total_bytes = total_bytes + #chunk
      if total_bytes > max_read then
        log_warn('Response exceeded max frame size')
        return finish(nil, 'payload_too_large')
      end
      chunks[#chunks + 1] = chunk
      if chunk:find('\n', 1, true) then
        break
      end
    else
      if is_timed_out() then
        log_warn('TCP read timed out')
        return finish(nil, 'timeout')
      end
      sf.sleep(POLL_INTERVAL_MS)
    end
  end

  if total_bytes == 0 then
    log_warn('Empty response from PC server')
    return finish(nil, 'bad_response')
  end

  log_verbose('tcp: received response bytes=' .. tostring(total_bytes))
  return finish(table.concat(chunks), nil)
end

---------------------------------------------------------------------------------------------------
-- Android 10+ clipboard reader
--
-- On Android 10+, ClipboardManager.getPrimaryClip() returns null to background services (including
-- AccessibilityService) unless one of SandFly's own windows currently holds input focus. When
-- sf.clipboard.get() returns nil/empty, we briefly attach a 1x1 transparent TYPE_ACCESSIBILITY_OVERLAY
-- View hidden from accessibility (so SandFly speaks nothing and focus stays undisturbed), wait a
-- single frame for window focus, re-read sf.clipboard.get(), and remove the View immediately.

local function read_clipboard_history_fallback(service)
  if not service then
    return nil
  end
  local ok, b64_str = pcall(function()
    local ClipboardHistory = java.import('io.github.aaron_gh.sandfly.utils.ClipboardHistory')
    local StandardCharsets = java.import('java.nio.charset.StandardCharsets')
    local Base64 = java.import('android.util.Base64')
    local entries = ClipboardHistory:entries(service)
    if not entries or entries:size() <= 0 then
      return nil
    end
    local top = entries:get(0)
    if not top then
      return nil
    end
    local utf8_bytes = top:getBytes(StandardCharsets.UTF_8)
    return Base64:encodeToString(utf8_bytes, Base64.NO_WRAP)
  end)
  if not ok or type(b64_str) ~= 'string' or b64_str == '' then
    return nil
  end
  local decoded = base64_decode(b64_str)
  if decoded == '' then
    return nil
  end
  return decoded
end

local function read_clipboard_via_overlay_focus()
  if type(java) ~= 'table' or type(java.import) ~= 'function' or type(java.new) ~= 'function' or type(java.proxy) ~= 'function' then
    return nil
  end

  local ok_imp, SandFlyService, Looper, Handler, View, PixelFormat, LayoutParams = pcall(function()
    return java.import('io.github.aaron_gh.sandfly.screenreader.SandFlyService'),
      java.import('android.os.Looper'),
      java.import('android.os.Handler'),
      java.import('android.view.View'),
      java.import('android.graphics.PixelFormat'),
      java.import('android.view.WindowManager$LayoutParams')
  end)
  if not ok_imp then
    log_warn('Overlay clipboard import failed:', tostring(SandFlyService))
    return nil
  end

  local svc_ok, service = pcall(function()
    return SandFlyService:getInstance()
  end)
  if not svc_ok or not service then
    return nil
  end

  local wm_ok, wm = pcall(function()
    return service:getSystemService('window')
  end)
  if not wm_ok or not wm then
    return read_clipboard_history_fallback(service)
  end

  local h_ok, main_handler = pcall(function()
    return java.new(Handler, Looper:getMainLooper())
  end)
  if not h_ok or not main_handler then
    return read_clipboard_history_fallback(service)
  end

  local type_overlay = LayoutParams.TYPE_ACCESSIBILITY_OVERLAY or 2032
  local fmt_translucent = PixelFormat.TRANSLUCENT or -3
  local base_flags = (LayoutParams.FLAG_NOT_TOUCHABLE or 0x00000010)
    | (LayoutParams.FLAG_NOT_TOUCH_MODAL or 0x00000020)
  local flag_alt_im = LayoutParams.FLAG_ALT_FOCUSABLE_IM or 0x00020000
  local soft_unchanged = LayoutParams.SOFT_INPUT_STATE_UNCHANGED or 1
  local soft_hidden = LayoutParams.SOFT_INPUT_STATE_ALWAYS_HIDDEN or 3
  local ifa_hide = View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS or 4

  local view = nil
  local params = nil
  local added = false
  local add_done = false
  local cancelled = false
  local update_applied = false
  local removed = false

  local post_ok, post_err = pcall(function()
    local add_runnable = java.proxy('java.lang.Runnable', {
      run = function()
        if cancelled then
          add_done = true
          return
        end
        local add_ok, err = pcall(function()
          local v = java.new(View, service)
          v:setAlpha(0.0)
          v:setImportantForAccessibility(ifa_hide)
          local lp = java.new(LayoutParams)
          lp.type = type_overlay
          lp.format = fmt_translucent
          lp.width = 1
          lp.height = 1
          lp.flags = base_flags | flag_alt_im
          lp.softInputMode = soft_unchanged
          wm:addView(v, lp)
          view = v
          params = lp
          added = true
        end)
        if not add_ok then
          log_warn('Clipboard focus overlay addView failed:', tostring(err))
        end
        add_done = true
      end,
    })
    main_handler:post(add_runnable)
  end)
  if not post_ok then
    log_warn('Clipboard focus overlay post failed:', tostring(post_err))
    return read_clipboard_history_fallback(service)
  end

  local started = now_ms()
  local deadline = started + OVERLAY_FOCUS_TIMEOUT_MS
  local dropped_alt_im = false
  local alt_im_focused_polls = 0
  local plain_focused_polls = 0
  local confirmed_empty = false
  local result_text = nil

  while now_ms() < deadline do
    sf.sleep(OVERLAY_POLL_MS)

    if add_done and not added then
      break
    end

    if added and view then
      local g_ok, txt = pcall(sf.clipboard.get)
      if g_ok and type(txt) == 'string' and txt ~= '' then
        result_text = txt
        break
      end

      local f_ok, has_focus = pcall(function()
        return view:hasWindowFocus()
      end)
      local focused = f_ok and has_focus == true

      if not dropped_alt_im then
        if focused then
          alt_im_focused_polls = alt_im_focused_polls + 1
        end
        -- If ALT_FOCUSABLE_IM focused once with nil clipboard or did not focus in time,
        -- drop FLAG_ALT_FOCUSABLE_IM (matching SandFly ClipboardHistoryOverlay focus flags).
        if alt_im_focused_polls >= 1 or (now_ms() - started) >= OVERLAY_ALT_IM_FALLBACK_MS then
          dropped_alt_im = true
          pcall(function()
            local upd_runnable = java.proxy('java.lang.Runnable', {
              run = function()
                if not cancelled and added and view and params then
                  pcall(function()
                    params.flags = base_flags
                    params.softInputMode = soft_hidden
                    wm:updateViewLayout(view, params)
                  end)
                end
                update_applied = true
              end,
            })
            main_handler:post(upd_runnable)
          end)
        end
      elseif update_applied and focused then
        plain_focused_polls = plain_focused_polls + 1
        if plain_focused_polls >= 2 then
          confirmed_empty = true
          break
        end
      end
    end
  end

  cancelled = true
  local clean_ok = pcall(function()
    local rem_runnable = java.proxy('java.lang.Runnable', {
      run = function()
        if added and view then
          pcall(function()
            wm:removeView(view)
          end)
          added = false
        end
        removed = true
      end,
    })
    main_handler:post(rem_runnable)
  end)
  if clean_ok then
    local clean_deadline = now_ms() + OVERLAY_CLEANUP_TIMEOUT_MS
    while not removed and now_ms() < clean_deadline do
      sf.sleep(15)
    end
  end

  if type(result_text) == 'string' and result_text ~= '' then
    log_verbose('clipboard: overlay focus read ok bytes=' .. tostring(#result_text))
    return result_text
  end
  if not confirmed_empty then
    local fb_text = read_clipboard_history_fallback(service)
    if type(fb_text) == 'string' and fb_text ~= '' then
      log_verbose('clipboard: fallback history read ok bytes=' .. tostring(#fb_text))
    else
      log_verbose('clipboard: overlay focus did not acquire text')
    end
    return fb_text
  end
  log_verbose('clipboard: overlay focus confirmed empty clipboard')
  return nil
end

local function read_android_clipboard()
  local clip_ok, text = pcall(sf.clipboard.get)
  if not clip_ok then
    log_warn('Clipboard read failed:', tostring(text))
    return nil, 'clipboard_permission'
  end
  if type(text) == 'string' and text ~= '' then
    log_verbose('clipboard: direct read ok bytes=' .. tostring(#text))
    return text, nil
  end

  log_verbose('clipboard: direct read empty, trying overlay focus')
  local focused_text = read_clipboard_via_overlay_focus()
  if type(focused_text) == 'string' and focused_text ~= '' then
    return focused_text, nil
  end
  return nil, 'clipboard_empty'
end

---------------------------------------------------------------------------------------------------
-- Protocol error mapping & command handlers

local SERVER_ERROR_KEYS = {
  unauthorized = 'unauthorized',
  payload_too_large = 'payload_too_large',
  clipboard_error = 'pc_clipboard_error',
  bad_request = 'bad_response',
}

local function map_server_error(code)
  if type(code) == 'string' and SERVER_ERROR_KEYS[code] then
    return SERVER_ERROR_KEYS[code]
  end
  return 'bad_response'
end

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

  local frame, frame_err = encode_frame({
    op = 'set',
    token = cfg.token,
    text = text,
  })
  if not frame then
    log_verbose('send_to_pc: frame rejected (' .. tostring(frame_err) .. ', text_bytes=' .. tostring(#text) .. ')')
    announce(frame_err)
    return
  end

  local raw_resp, net_err = tcp_exchange(cfg.host, cfg.port, frame)
  if not raw_resp then
    log_verbose('send_to_pc: network exchange failed (' .. tostring(net_err) .. ')')
    announce(net_err)
    return
  end

  local resp, dec_err = decode_frame(raw_resp)
  if not resp then
    log_warn('Malformed JSON response on set')
    announce(dec_err)
    return
  end

  if resp.ok == true then
    log_verbose('send_to_pc: completed ok sent_bytes=' .. tostring(#text))
    announce('sent')
  else
    log_warn('Server rejected set:', tostring(resp.error))
    announce(map_server_error(resp.error))
  end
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
  local frame, frame_err = encode_frame({
    op = 'get',
    token = cfg.token,
  })
  if not frame then
    return nil, frame_err
  end

  local raw_resp, net_err = tcp_exchange(cfg.host, cfg.port, frame)
  if not raw_resp then
    log_verbose(tag .. ': network exchange failed (' .. tostring(net_err) .. ')')
    return nil, net_err
  end

  local resp, dec_err = decode_frame(raw_resp)
  if not resp then
    log_warn('Malformed JSON response on get')
    return nil, dec_err
  end

  if resp.ok ~= true then
    log_warn('Server rejected get:', tostring(resp.error))
    return nil, map_server_error(resp.error)
  end

  if type(resp.text) ~= 'string' or resp.text == '' then
    log_verbose(tag .. ': PC clipboard empty')
    return nil, 'pc_clipboard_empty'
  end

  local set_ok, set_err = pcall(sf.clipboard.set, resp.text)
  if not set_ok then
    log_warn('Clipboard write failed:', tostring(set_err))
    local err_str = tostring(set_err):lower()
    if err_str:find('permission', 1, true) then
      return nil, 'clipboard_permission'
    end
    return nil, 'clipboard_write_error'
  end

  return resp.text, nil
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

local function is_permission_error(err)
  return tostring(err):lower():find('permission', 1, true) ~= nil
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
