-- Behavioral test harness for sandfly-plugin/flyclip.lua
-- Simulates SandFly's sandboxed Lua 5.4 runtime (sf, json, java) and verifies
-- static manifest purity, Base64/UTF-8/emoji fidelity, UK/EN localization,
-- non-blocking SocketChannel polling, NetworkForeground lifecycle, and error handling.

local script_path = assert(arg[1], 'usage: lua flyclip_test.lua <path/to/flyclip.lua>')

local function read_all(path)
  local f = assert(io.open(path, 'rb'))
  local data = f:read('*a')
  f:close()
  return data
end

local source = read_all(script_path)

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
-- Minimal RFC 8259 JSON matching SandFly prelude.lua behavior

local json = {}
do
  local escapes = {
    ['"'] = '\\"', ['\\'] = '\\\\', ['\b'] = '\\b', ['\f'] = '\\f',
    ['\n'] = '\\n', ['\r'] = '\\r', ['\t'] = '\\t',
  }

  local function encode_string(s)
    return '"' .. s:gsub('[\0-\31"\\\127]', function(c)
      return escapes[c] or string.format('\\u%04x', c:byte())
    end) .. '"'
  end

  local function encode(v)
    local t = type(v)
    if v == nil then
      return 'null'
    elseif t == 'boolean' then
      return v and 'true' or 'false'
    elseif t == 'number' then
      return tostring(v)
    elseif t == 'string' then
      return encode_string(v)
    elseif t == 'table' then
      local parts = {}
      for k, val in pairs(v) do
        parts[#parts + 1] = encode_string(tostring(k)) .. ':' .. encode(val)
      end
      return '{' .. table.concat(parts, ',') .. '}'
    end
    error('unsupported json type: ' .. t)
  end

  local function skip(s, i)
    return s:find('[^ \t\r\n]', i) or (#s + 1)
  end

  local decode_val

  local function decode_str(s, i)
    local parts = {}
    local j = i + 1
    while true do
      local a, b, c = s:find('(["\\])', j)
      if not a then error('unclosed string') end
      parts[#parts + 1] = s:sub(j, a - 1)
      if c == '"' then
        return table.concat(parts), b + 1
      end
      local esc = s:sub(b + 1, b + 1)
      if esc == 'u' then
        local code = assert(tonumber(s:sub(b + 2, b + 5), 16), 'bad \\u escape')
        j = b + 6
        if code >= 0xD800 and code <= 0xDBFF and s:sub(j, j + 1) == '\\u' then
          local low = tonumber(s:sub(j + 2, j + 5), 16)
          if low and low >= 0xDC00 and low <= 0xDFFF then
            code = 0x10000 + (code - 0xD800) * 0x400 + (low - 0xDC00)
            j = j + 6
          end
        end
        parts[#parts + 1] = utf8.char(code)
      else
        local map = { b = '\b', f = '\f', n = '\n', r = '\r', t = '\t', ['"'] = '"', ['\\'] = '\\', ['/'] = '/' }
        parts[#parts + 1] = assert(map[esc], 'bad escape')
        j = b + 2
      end
    end
  end

  decode_val = function(s, i)
    i = skip(s, i)
    local c = s:sub(i, i)
    if c == '{' then
      local obj = {}
      i = skip(s, i + 1)
      if s:sub(i, i) == '}' then return obj, i + 1 end
      while true do
        if s:sub(i, i) ~= '"' then error('expected key') end
        local k
        k, i = decode_str(s, i)
        i = skip(s, i)
        if s:sub(i, i) ~= ':' then error('expected :') end
        local v
        v, i = decode_val(s, i + 1)
        obj[k] = v
        i = skip(s, i)
        local sep = s:sub(i, i)
        if sep == '}' then return obj, i + 1 end
        if sep ~= ',' then error('expected , or }') end
        i = skip(s, i + 1)
      end
    elseif c == '"' then
      return decode_str(s, i)
    elseif s:sub(i, i + 3) == 'true' then
      return true, i + 4
    elseif s:sub(i, i + 4) == 'false' then
      return false, i + 5
    elseif s:sub(i, i + 3) == 'null' then
      return nil, i + 4
    else
      local num_str = s:match('^-?%d+%.?%d*[eE]?[+-]?%d*', i)
      if not num_str then error('bad json at ' .. i) end
      return tonumber(num_str), i + #num_str
    end
  end

  json.encode = encode
  json.decode = function(s)
    local v, next_i = decode_val(s, 1)
    if skip(s, next_i) <= #s then error('trailing garbage') end
    return v
  end
end

---------------------------------------------------------------------------------------------------
-- Reference Base64 for mock android.util.Base64 (strictly enforces ASCII input/output)

local REF_ALPHA = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/'
local REF_ENC, REF_DEC = {}, {}
for i = 1, 64 do
  local ch = REF_ALPHA:sub(i, i)
  REF_ENC[i - 1] = ch
  REF_DEC[ch:byte()] = i - 1
end

local function ref_b64_encode(bytes, offset, len)
  offset = offset or 0
  len = len or (#bytes - offset)
  local slice = bytes:sub(offset + 1, offset + len)
  local out = {}
  for i = 1, #slice, 3 do
    local b1, b2, b3 = slice:byte(i, i + 2)
    local n = (b1 << 16) | ((b2 or 0) << 8) | (b3 or 0)
    out[#out + 1] = REF_ENC[(n >> 18) & 63]
      .. REF_ENC[(n >> 12) & 63]
      .. (b2 and REF_ENC[(n >> 6) & 63] or '=')
      .. (b3 and REF_ENC[n & 63] or '=')
  end
  return table.concat(out)
end

local function ref_b64_decode(str)
  assert_true(type(str) == 'string', 'Base64.decode expects string')
  assert_true(str:match('^[A-Za-z0-9+/=]*$') ~= nil, 'Lua->Java Base64 must be pure ASCII')
  local out = {}
  local buf, bits = 0, 0
  for i = 1, #str do
    local c = str:byte(i)
    if c == 61 then break end
    local v = REF_DEC[c]
    if v then
      buf = (buf << 6) | v
      bits = bits + 6
      if bits >= 8 then
        bits = bits - 8
        out[#out + 1] = string.char((buf >> bits) & 255)
        buf = buf & ((1 << bits) - 1)
      end
    end
  end
  return table.concat(out)
end

---------------------------------------------------------------------------------------------------
-- 1. Static manifest purity test (runs local manifest = { ... } in completely empty environment)

do
  local s = assert(source:find('local manifest = {', 1, true), 'manifest not found')
  local depth = 0
  local end_pos = nil
  local i = source:find('{', s, true)
  local in_s, in_d, in_c, esc = false, false, false, false
  while i <= #source do
    local ch = source:sub(i, i)
    if in_c then
      if ch == '\n' then in_c = false end
    elseif in_s then
      if esc then esc = false elseif ch == '\\' then esc = true elseif ch == "'" then in_s = false end
    elseif in_d then
      if esc then esc = false elseif ch == '\\' then esc = true elseif ch == '"' then in_d = false end
    elseif ch == '-' and source:sub(i + 1, i + 1) == '-' then
      in_c = true
      i = i + 1
    elseif ch == "'" then
      in_s = true
    elseif ch == '"' then
      in_d = true
    elseif ch == '{' then
      depth = depth + 1
    elseif ch == '}' then
      depth = depth - 1
      if depth == 0 then
        end_pos = i
        break
      end
    end
    i = i + 1
  end
  assert_true(end_pos ~= nil, 'manifest closing brace not found')
  local chunk_src = source:sub(s, end_pos) .. '\nreturn manifest'
  local fn, err = load(chunk_src, '@manifest', 't', {})
  assert_true(fn ~= nil, 'manifest failed static load: ' .. tostring(err))
  local m = fn()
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
-- Sandbox builder for loading flyclip.lua with controlled sf & java mocks

local function create_harness(opts)
  opts = opts or {}
  local state = {
    settings = {
      host = opts.host ~= nil and opts.host or '192.168.1.42',
      port = opts.port ~= nil and opts.port or 8765,
      token = opts.token ~= nil and opts.token or 'secret-token-123',
    },
    clipboard = opts.clipboard,
    clipboard_set_calls = {},
    messages = {},
    logs = {},
    info_logs = {},
    sleeps = {},
    clock_ms = 1000,
    commands = {},
    opened_sockets = 0,
    closed_sockets = 0,
    last_host = nil,
    last_port = nil,
    sent_frames = {},
    nf_acquired = 0,
    nf_released = 0,
    overlay_added = 0,
    overlay_updated = 0,
    overlay_removed = 0,
    overlay_params = nil,
    active_overlay = nil,
    unexpected_imports = {},
    input_focused_calls = 0,
    perform_calls = {},
    sleeps_at_clipboard_set = nil,
  }

  local main_queue = {}

  local function pump_main_looper()
    if state.clock_ms < (opts.main_looper_busy_until or 0) then
      return
    end
    while #main_queue > 0 do
      local task = table.remove(main_queue, 1)
      if type(task) == 'function' then
        task()
      elseif type(task) == 'table' and type(task.run) == 'function' then
        task:run()
      end
    end
    local ov = state.active_overlay
    if ov and not opts.overlay_never_focuses then
      ov._ticks = ov._ticks + 1
      ov._focused = ov._ticks >= (opts.overlay_focus_ticks or 1)
        and ov._ticks < (opts.overlay_unfocus_ticks or math.huge)
    end
  end
  state.pump_main_looper = pump_main_looper

  local sf = {
    language = function() return opts.language end,
    locale = function() return opts.locale or 'en-US' end,
    clock = function() return state.clock_ms end,
    sleep = function(ms)
      state.sleeps[#state.sleeps + 1] = ms
      state.clock_ms = state.clock_ms + ms
      pump_main_looper()
      if opts.on_sleep then
        opts.on_sleep(ms, state)
      end
    end,
    message = function(text)
      state.messages[#state.messages + 1] = text
    end,
    log = {
      info = function(...)
        local parts = {}
        for i = 1, select('#', ...) do
          parts[i] = tostring(select(i, ...))
        end
        state.info_logs[#state.info_logs + 1] = table.concat(parts, ' ')
      end,
      warn = function(...)
        local parts = {}
        for i = 1, select('#', ...) do
          parts[i] = tostring(select(i, ...))
        end
        state.logs[#state.logs + 1] = table.concat(parts, ' ')
      end,
    },
    settings = {
      get = function(key)
        return state.settings[key]
      end,
    },
    clipboard = {
      get = function()
        if opts.clipboard_get_error then
          error(opts.clipboard_get_error)
        end
        if opts.background_clipboard_blocked then
          if state.active_overlay and state.active_overlay._focused then
            if opts.focused_clipboard_get_error then
              error(opts.focused_clipboard_get_error)
            end
            return state.clipboard
          end
          return nil
        end
        return state.clipboard
      end,
      set = function(text)
        if opts.clipboard_set_error then
          error(opts.clipboard_set_error)
        end
        state.clipboard = text
        state.clipboard_set_calls[#state.clipboard_set_calls + 1] = text
        state.sleeps_at_clipboard_set = #state.sleeps
      end,
    },
    screen = {
      -- opts.focused_field: nil (no input focus) or { editable = bool, perform_error = msg, perform_result = v }.
      inputFocused = function()
        state.input_focused_calls = state.input_focused_calls + 1
        if opts.input_focused_error then
          error(opts.input_focused_error)
        end
        local spec = opts.focused_field
        if spec == nil then
          return nil
        end
        local item = { editable = spec.editable, focused = true }
        function item:perform(action, args)
          state.perform_calls[#state.perform_calls + 1] = {
            action = action,
            args = args,
            clipboard = state.clipboard,
            sleeps_before = #state.sleeps,
          }
          if spec.perform_error then
            error(spec.perform_error)
          end
          if spec.perform_result ~= nil then
            return spec.perform_result
          end
          return true
        end
        return item
      end,
    },
    onCommand = function(id, fn)
      state.commands[id] = fn
    end,
  }

  -- Mock Java classes
  local Base64Class = {
    DEFAULT = 0,
    NO_WRAP = 2,
    decode = function(_, b64_str, _)
      return { _bytes = ref_b64_decode(b64_str) }
    end,
    encodeToString = function(_, byte_arr, a, b, c)
      if c ~= nil then
        return ref_b64_encode(byte_arr._bytes, a, b)
      end
      return ref_b64_encode(byte_arr._bytes, 0, #byte_arr._bytes)
    end,
  }

  local ByteBufferClass = {
    wrap = function(_, byte_arr)
      local pos = 1
      local bytes = byte_arr._bytes
      return {
        _bytes = bytes,
        hasRemaining = function() return pos <= #bytes end,
        _consume = function(n)
          local chunk = bytes:sub(pos, pos + n - 1)
          pos = pos + #chunk
          return chunk
        end,
      }
    end,
    allocate = function(_, cap)
      local buf_obj = { _bytes = '', _cap = cap }
      function buf_obj:clear() self._bytes = '' end
      function buf_obj:array() return { _bytes = self._bytes } end
      function buf_obj:arrayOffset() return 0 end
      return buf_obj
    end,
  }

  local InetSocketAddressClass = { _tag = 'InetSocketAddress' }

  local NetworkForegroundClass = {
    acquire = function()
      state.nf_acquired = state.nf_acquired + 1
      if opts.nf_acquire_delay_ms then
        state.clock_ms = state.clock_ms + opts.nf_acquire_delay_ms
      end
      return {
        release = function()
          state.nf_released = state.nf_released + 1
        end,
      }
    end,
  }

  local SocketChannelClass = {
    open = function()
      state.opened_sockets = state.opened_sockets + 1
      local connect_polls = 0
      local write_chunks = {}
      local read_idx = 0
      local response_chunks = opts.response_chunks or { '{"ok":true}\n' }
      local ch = {}

      function ch:configureBlocking(flag)
        assert_eq(flag, false, 'SocketChannel must be non-blocking')
      end

      function ch:connect(addr)
        state.last_host = addr.host
        state.last_port = addr.port
        if opts.connect_error then
          error(opts.connect_error)
        end
        return false
      end

      function ch:finishConnect()
        connect_polls = connect_polls + 1
        if opts.finish_connect_error then
          error(opts.finish_connect_error)
        end
        if opts.connect_hang then
          return false
        end
        local need = opts.connect_polls_needed or 2
        return connect_polls >= need
      end

      function ch:write(wbuf)
        if opts.write_error then
          error(opts.write_error)
        end
        local step = opts.write_chunk_size or 65536
        local piece = wbuf._consume(step)
        write_chunks[#write_chunks + 1] = piece
        if not wbuf:hasRemaining() then
          state.sent_frames[#state.sent_frames + 1] = table.concat(write_chunks)
        end
        return #piece
      end

      function ch:read(rbuf)
        if opts.read_error then
          error(opts.read_error)
        end
        if opts.read_hang then
          return 0
        end
        read_idx = read_idx + 1
        local item = response_chunks[read_idx]
        if item == nil then
          return -1
        end
        if item == '' then
          return 0
        end
        rbuf._bytes = item
        return #item
      end

      function ch:close()
        state.closed_sockets = state.closed_sockets + 1
      end

      return ch
    end,
  }

  local java_mod = nil
  if not opts.no_java then
    local LooperClass = {
      _main = { _tag = 'MainLooper' },
      getMainLooper = function(self) return self._main end,
    }
    local HandlerClass = { _tag = 'Handler' }
    local ViewClass = {
      _tag = 'View',
      IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS = 4,
    }
    local PixelFormatClass = {
      TRANSLUCENT = -3,
    }
    local LayoutParamsClass = {
      _tag = 'LayoutParams',
      TYPE_ACCESSIBILITY_OVERLAY = 2032,
      FLAG_NOT_FOCUSABLE = 0x00000008,
      FLAG_NOT_TOUCHABLE = 0x00000010,
      FLAG_NOT_TOUCH_MODAL = 0x00000020,
      FLAG_ALT_FOCUSABLE_IM = 0x00020000,
      SOFT_INPUT_STATE_UNCHANGED = 1,
    }
    local WindowManagerObj = {
      addView = function(_, view, params)
        if opts.overlay_add_error then
          error(opts.overlay_add_error, 0)
        end
        assert_eq(params.type, 2032, 'overlay must use TYPE_ACCESSIBILITY_OVERLAY')
        assert_eq(params.flags & 0x00000008, 0, 'overlay must not set FLAG_NOT_FOCUSABLE')
        assert_true(params.width >= 1 and params.height >= 1, 'overlay must have non-zero size')
        view._params = {
          type = params.type,
          flags = params.flags,
          format = params.format,
          width = params.width,
          height = params.height,
          softInputMode = params.softInputMode,
        }
        view._focused = false
        view._ticks = 0
        state.overlay_added = state.overlay_added + 1
        state.overlay_params = view._params
        state.active_overlay = view
      end,
      updateViewLayout = function()
        state.overlay_updated = state.overlay_updated + 1
      end,
      removeView = function(_, view)
        if state.active_overlay == view then
          view._focused = false
          state.active_overlay = nil
        end
        state.overlay_removed = state.overlay_removed + 1
      end,
    }
    local ServiceObj = {
      getSystemService = function(_, svc)
        if svc == 'window' then
          return WindowManagerObj
        end
        error('unexpected getSystemService: ' .. tostring(svc))
      end,
    }
    local SandFlyServiceClass = {
      getInstance = function()
        if opts.no_sandfly_service then
          return nil
        end
        return ServiceObj
      end,
    }

    java_mod = {
      import = function(name)
        if name == 'java.nio.channels.SocketChannel' then return SocketChannelClass end
        if name == 'java.net.InetSocketAddress' then return InetSocketAddressClass end
        if name == 'java.nio.ByteBuffer' then return ByteBufferClass end
        if name == 'android.util.Base64' then return Base64Class end
        if name == 'android.os.Looper' then return LooperClass end
        if name == 'android.os.Handler' then return HandlerClass end
        if name == 'android.view.View' then return ViewClass end
        if name == 'android.graphics.PixelFormat' then return PixelFormatClass end
        if name == 'android.view.WindowManager$LayoutParams' then return LayoutParamsClass end
        if name == 'io.github.aaron_gh.sandfly.screenreader.SandFlyService' then return SandFlyServiceClass end
        if name == 'io.github.aaron_gh.sandfly.screenreader.network.NetworkForeground' then
          if opts.no_network_foreground then
            error('ClassNotFoundException: NetworkForeground')
          end
          return NetworkForegroundClass
        end
        -- Recorded as well, since the plugin may catch the error.
        state.unexpected_imports[#state.unexpected_imports + 1] = tostring(name)
        error('unexpected java.import: ' .. tostring(name))
      end,
      new = function(cls, a, b)
        if cls == InetSocketAddressClass then
          assert_eq(math.type(b), 'integer', 'port passed to InetSocketAddress must be integer')
          return {
            host = a,
            port = b,
            isUnresolved = function() return opts.unresolved == true end,
          }
        elseif cls == HandlerClass then
          assert_eq(a, LooperClass._main, 'Handler must bind to main Looper')
          return {
            post = function(_, runnable)
              main_queue[#main_queue + 1] = runnable
              return true
            end,
          }
        elseif cls == ViewClass then
          assert_eq(a, ServiceObj, 'View must be constructed with SandFlyService')
          local v = { _alpha = 1.0, _ifa = 0, _focused = false }
          function v:setAlpha(val) self._alpha = val end
          function v:setImportantForAccessibility(val) self._ifa = val end
          function v:hasWindowFocus() return self._focused == true end
          return v
        elseif cls == LayoutParamsClass then
          return {
            type = 0,
            flags = 0,
            format = 0,
            width = 0,
            height = 0,
            softInputMode = 0,
          }
        end
        error('unexpected java.new class')
      end,
      proxy = function(iface, impl)
        assert_eq(iface, 'java.lang.Runnable', 'java.proxy interface')
        return impl
      end,
    }
  end

  local env = {
    assert = assert, error = error, ipairs = ipairs, next = next, pairs = pairs,
    pcall = pcall, xpcall = xpcall, select = select, tonumber = tonumber,
    tostring = tostring, type = type, string = string, table = table,
    math = math, utf8 = utf8, coroutine = coroutine,
    os = { time = os.time, clock = os.clock, date = os.date, difftime = os.difftime },
    json = json,
    sf = sf,
    java = java_mod,
  }

  local src_to_load = source
  if opts.verbose_log ~= nil then
    local replaced, count = src_to_load:gsub(
      'local VERBOSE_LOG = false %-%- flyclip:verbose%-log',
      'local VERBOSE_LOG = ' .. (opts.verbose_log and 'true' or 'false')
    )
    assert_eq(count, 1, 'expected exactly one flyclip:verbose-log marker')
    src_to_load = replaced
  end

  local chunk, err = load(src_to_load, '@flyclip.lua', 't', env)
  assert_true(chunk ~= nil, 'failed to load flyclip.lua: ' .. tostring(err))
  chunk()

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
    response_chunks = { '', '{"ok":', 'true}\n' },
  })
  st.commands.send_to_pc()

  assert_eq(st.last_host, '192.168.1.50', 'sanitized host')
  assert_eq(st.last_port, 8765, 'port')
  assert_eq(#st.sent_frames, 1, 'one NDJSON frame sent')
  assert_true(st.sent_frames[1]:sub(-1) == '\n', 'frame ends with newline')
  local decoded = json.decode(st.sent_frames[1]:sub(1, -2))
  assert_eq(decoded.op, 'set', 'op=set')
  assert_eq(decoded.token, ' tok with spaces ', 'token preserved without trimming')
  assert_eq(decoded.text, payload_text, 'UTF-8 + emoji preserved losslessly')
  assert_eq(st.messages[1], 'Надіслано на ПК', 'UK success message')
  assert_eq(st.opened_sockets, 1, 'socket opened')
  assert_eq(st.closed_sockets, 1, 'socket closed')
  assert_eq(st.nf_acquired, 1, 'NetworkForeground acquired')
  assert_eq(st.nf_released, 1, 'NetworkForeground released')
  assert_true(#st.sleeps >= 3, 'sf.sleep called for HyperOS yield + connect/read polling')
end

---------------------------------------------------------------------------------------------------
-- 3. Happy path: get_from_pc with multi-chunk UTF-8 + emoji (EN fallback for unknown locale)

do
  local expected_text = 'З ПК на телефон 🎉🔥\r\nLine 2'
  local full_resp = json.encode({ ok = true, text = expected_text }) .. '\n'
  local mid = math.floor(#full_resp / 2)
  local st = create_harness({
    locale = 'de-DE',
    response_chunks = { full_resp:sub(1, mid), '', full_resp:sub(mid + 1) },
  })
  st.commands.get_from_pc()

  assert_eq(st.clipboard, expected_text, 'clipboard updated with exact UTF-8 + emoji')
  assert_eq(#st.clipboard_set_calls, 1, 'clipboard.set called once')
  assert_eq(st.messages[1], 'Received from PC', 'fallback EN success message')
  assert_eq(st.closed_sockets, 1, 'socket closed')
  assert_eq(st.nf_released, 1, 'lease released')
end

---------------------------------------------------------------------------------------------------
-- 4. Empty clipboard edge cases (never wipe opposite clipboard)

do
  local st = create_harness({ locale = 'uk', clipboard = '' })
  st.commands.send_to_pc()
  assert_eq(st.messages[1], 'Буфер обміну порожній', 'empty phone clipboard UK')
  assert_eq(st.opened_sockets, 0, 'must not connect when phone clipboard is empty')

  local st2 = create_harness({ locale = 'en-US', clipboard = 'keep-me', response_chunks = { '{"ok":true,"text":""}\n' } })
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
-- 6. Server errors, malformed JSON, empty response, client-side >1 MiB guard

do
  local cases = {
    { resp = '{"ok":false,"error":"unauthorized"}\n', locale = 'uk', want = 'Невірний токен доступу' },
    { resp = '{"ok":false,"error":"payload_too_large"}\n', locale = 'uk', want = 'Текст занадто великий' },
    { resp = '{"ok":false,"error":"clipboard_error"}\n', locale = 'uk', want = 'Помилка буфера обміну на ПК' },
    { resp = '{"ok":false,"error":"bad_request"}\n', locale = 'en', want = 'Invalid response from PC' },
    { resp = 'not-json\n', locale = 'uk', want = 'Некоректна відповідь сервера ПК' },
    { resp = nil, locale = 'en', want = 'Invalid response from PC' },
  }
  for idx, c in ipairs(cases) do
    local chunks = c.resp and { c.resp } or {}
    local st = create_harness({ locale = c.locale, clipboard = 'hello', response_chunks = chunks })
    st.commands.send_to_pc()
    assert_eq(st.messages[1], c.want, 'error case #' .. idx)
    assert_eq(st.closed_sockets, 1, 'socket closed on error case #' .. idx)
    assert_eq(st.nf_released, 1, 'lease released on error case #' .. idx)
    -- Verify token & clipboard never leaked into logs
    for _, line in ipairs(st.logs) do
      assert_true(not line:find('secret-token-123', 1, true), 'token leaked in log')
      assert_true(not line:find('hello', 1, true), 'clipboard text leaked in log')
    end
  end

  local big = create_harness({ locale = 'en', clipboard = string.rep('a', 1024 * 1024 + 10) })
  big.commands.send_to_pc()
  assert_eq(big.messages[1], 'Text is too large', 'client-side 1 MiB guard')
  assert_eq(big.opened_sockets, 0, 'no socket opened for >1 MiB payload')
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
-- 9. Large payload (256 KiB UTF-8) Base64 & chunked transfer performance check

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
  local decoded = json.decode(st.sent_frames[1]:sub(1, -2))
  assert_eq(decoded.text, large_text, '256 KiB UTF-8 + emoji exact match')
end

---------------------------------------------------------------------------------------------------
-- 10. Android 10+ background clipboard block (sf.clipboard.get() is nil until SandFly overlay focuses)

-- However the read ends, the overlay is never changed once shown and is gone afterwards, and no
-- other Java class, such as SandFly's ClipboardHistory, is asked for the text.
local function assert_overlay_clean(st, label)
  assert_eq(st.overlay_updated, 0, 'overlay must not change once shown: ' .. label)
  assert_eq(st.overlay_removed, st.overlay_added, 'overlay removed as often as added: ' .. label)
  assert_true(st.active_overlay == nil, 'no overlay left behind: ' .. label)
  assert_eq(table.concat(st.unexpected_imports, ', '), '', 'unexpected Java classes: ' .. label)
end

local function assert_nothing_sent(st, want, label)
  assert_eq(st.messages[1], want, 'spoken message: ' .. label)
  assert_eq(#st.messages, 1, 'speaks once: ' .. label)
  assert_eq(st.opened_sockets, 0, 'nothing may be sent to the PC: ' .. label)
  assert_overlay_clean(st, label)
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
    assert_overlay_clean(st, label)
    -- FLAG_NOT_TOUCHABLE | FLAG_NOT_TOUCH_MODAL | FLAG_ALT_FOCUSABLE_IM and SOFT_INPUT_STATE_UNCHANGED:
    -- the overlay takes window focus and leaves an open on-screen keyboard alone.
    assert_eq(st.overlay_params.flags, 0x00020030, 'overlay flags: ' .. label)
    assert_eq(st.overlay_params.softInputMode, 1, 'overlay softInputMode: ' .. label)
    local decoded = json.decode(st.sent_frames[1]:sub(1, -2))
    assert_eq(decoded.text, clip_text, 'live clipboard sent: ' .. label)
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
    response_chunks = { json.encode({ ok = true, text = secret_pc_clip }) .. '\n' },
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

local function pc_text_response(text)
  return { json.encode({ ok = true, text = text }) .. '\n' }
end

do
  -- Success (UK and EN): text on the phone clipboard, exactly one perform('paste'), no sf.sleep after set.
  local pc_text = 'Текст із ПК для вставки 🚀\nрядок 2'
  for _, c in ipairs({ { locale = 'uk-UA', want = 'Вставлено з ПК' }, { locale = 'en-US', want = 'Pasted from PC' } }) do
    local st = create_harness({
      locale = c.locale,
      clipboard = 'old phone text',
      response_chunks = pc_text_response(pc_text),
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
    local decoded = json.decode(st.sent_frames[1]:sub(1, -2))
    assert_eq(decoded.op, 'get', 'paste_from_pc sends op=get ' .. c.locale)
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
      local o = { locale = l.locale, clipboard = 'old', response_chunks = pc_text_response('from pc') }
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
      local o = { locale = l.locale, clipboard = 'old', response_chunks = pc_text_response('from pc') }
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
        response_chunks = pc_text_response('from pc'),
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
    { opts = { response_chunks = { '{"ok":true,"text":""}\n' } }, uk = 'Буфер ПК порожній', en = 'PC clipboard is empty' },
    { opts = { response_chunks = { '{"ok":false,"error":"unauthorized"}\n' } }, uk = 'Невірний токен доступу', en = 'Invalid access token' },
    { opts = { response_chunks = { '{"ok":false,"error":"clipboard_error"}\n' } }, uk = 'Помилка буфера обміну на ПК', en = 'PC clipboard error' },
    { opts = { response_chunks = { 'not-json\n' } }, uk = 'Некоректна відповідь сервера ПК', en = 'Invalid response from PC' },
    { opts = { finish_connect_error = 'java.net.ConnectException: Connection refused' }, uk = 'Не вдалося підключитися до ПК', en = 'Could not connect to PC' },
    { opts = { connect_hang = true }, uk = 'Час очікування підключення до ПК вичерпано', en = 'Connection to PC timed out' },
    { opts = { host = '   ' }, uk = 'Вкажіть IP ПК і токен у налаштуваннях FlyClip', en = 'Set PC IP and token in FlyClip settings' },
    { opts = { no_java = true }, uk = 'Плагіну FlyClip потрібен дозвіл java', en = 'FlyClip requires the java permission' },
    { opts = { clipboard_set_error = 'This script needs the clipboard permission', response_chunks = pc_text_response('from pc') }, uk = 'Плагіну FlyClip потрібен дозвіл clipboard', en = 'FlyClip requires the clipboard permission' },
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
      response_chunks = pc_text_response('from pc'),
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
    response_chunks = pc_text_response(secret_text),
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
    response_chunks = pc_text_response(secret_text),
    focused_field = { editable = false },
  })
  st_quiet.commands.paste_from_pc()
  assert_eq(#st_quiet.info_logs, 0, 'verbose=false paste_from_pc must not emit info logs')
end

print('OK: all flyclip.lua behavioral tests passed')
