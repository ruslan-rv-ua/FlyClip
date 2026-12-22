-- SandFly bridge for FlyClip end-to-end tests.
--
-- Runs a (personalized) flyclip.lua inside a minimal emulation of the SandFly Lua 5.4 runtime.
-- The emulated java.nio.channels.SocketChannel does not open sockets itself: every complete
-- request frame produced by the plugin is relayed over stdio to the Go test, which forwards the
-- exact bytes to the real FlyClip.exe and returns the server response.
--
-- Settings are taken from the plugin manifest defaults, exactly like SandFly does right after import.
--
-- Stdio protocol (one line per message, base64 payloads, "-" means empty):
--   Lua -> Go  : READY                          plugin loaded with manifest default settings
--   Go  -> Lua : SEND <b64 android clipboard>   run send_to_pc with this Android clipboard
--   Go  -> Lua : GET <b64 android clipboard>    run get_from_pc starting from this Android clipboard
--   Go  -> Lua : QUIT
--   Lua -> Go  : FRAME <host> <port> <b64 frame>
--   Go  -> Lua : RESP <b64 response bytes>
--   Lua -> Go  : DONE <b64 spoken message> <b64 android clipboard>

local plugin_path = assert(arg[1], 'usage: lua sandfly_bridge.lua <path/to/flyclip.lua> [locale]')
local locale = arg[2] or 'uk-UA'

local function read_all(path)
  local f = assert(io.open(path, 'rb'))
  local data = f:read('a')
  f:close()
  return data
end

local source = read_all(plugin_path)

---------------------------------------------------------------------------------------------------
-- Base64 (stdio transport and mock android.util.Base64)

local ALPHA = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/'
local ENC, DEC = {}, {}
for i = 1, 64 do
  local ch = ALPHA:sub(i, i)
  ENC[i - 1] = ch
  DEC[ch:byte()] = i - 1
end

local function b64_encode(bytes)
  local out = {}
  for i = 1, #bytes, 3 do
    local b1, b2, b3 = bytes:byte(i, i + 2)
    local n = (b1 << 16) | ((b2 or 0) << 8) | (b3 or 0)
    out[#out + 1] = ENC[(n >> 18) & 63]
      .. ENC[(n >> 12) & 63]
      .. (b2 and ENC[(n >> 6) & 63] or '=')
      .. (b3 and ENC[n & 63] or '=')
  end
  return table.concat(out)
end

local function b64_decode(str)
  local out = {}
  local buf, bits = 0, 0
  for i = 1, #str do
    local c = str:byte(i)
    if c == 61 then break end
    local v = DEC[c]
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

local function wire_encode(s)
  if s == nil or s == '' then return '-' end
  return b64_encode(s)
end

local function wire_decode(s)
  if s == nil or s == '-' or s == '' then return '' end
  return b64_decode(s)
end

---------------------------------------------------------------------------------------------------
-- Minimal RFC 8259 JSON mirroring SandFly prelude.lua (same behavior as sandfly-plugin/testdata/plugin_test.lua)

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
-- Manifest defaults (SandFly loads `local manifest = { ... }` statically in an empty environment)

local function extract_manifest(src)
  local s = assert(src:find('local manifest = {', 1, true), 'manifest not found')
  local i = src:find('{', s, true)
  local depth = 0
  local in_s, in_d, in_c, esc = false, false, false, false
  while i <= #src do
    local ch = src:sub(i, i)
    if in_c then
      if ch == '\n' then in_c = false end
    elseif in_s then
      if esc then esc = false elseif ch == '\\' then esc = true elseif ch == "'" then in_s = false end
    elseif in_d then
      if esc then esc = false elseif ch == '\\' then esc = true elseif ch == '"' then in_d = false end
    elseif ch == '-' and src:sub(i + 1, i + 1) == '-' then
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
        local fn = assert(load(src:sub(s, i) .. '\nreturn manifest', '@manifest', 't', {}))
        return fn()
      end
    end
    i = i + 1
  end
  error('manifest closing brace not found')
end

local manifest = extract_manifest(source)
local settings = {}
for _, item in ipairs(manifest.settings) do
  settings[item.key] = item.default
end

---------------------------------------------------------------------------------------------------
-- Stdio relay

local function send_line(...)
  io.stdout:write(table.concat({ ... }, ' '), '\n')
  io.stdout:flush()
end

local function relay_frame(host, port, frame)
  send_line('FRAME', host, tostring(port), wire_encode(frame))
  local line = io.stdin:read('l')
  if not line then
    error('bridge: stdin closed while waiting for RESP')
  end
  local payload = line:match('^RESP (%S+)%s*$')
  if not payload then
    error('bridge: unexpected line while waiting for RESP: ' .. line)
  end
  return wire_decode(payload)
end

---------------------------------------------------------------------------------------------------
-- SandFly runtime emulation

local state = { clipboard = '', messages = {}, clock_ms = 1000, active_overlay = nil }
local main_queue = {}

local function pump_main_looper()
  while #main_queue > 0 do
    local task = table.remove(main_queue, 1)
    if type(task) == 'function' then
      task()
    elseif type(task) == 'table' and type(task.run) == 'function' then
      task:run()
    end
  end
  if state.active_overlay then
    state.active_overlay._focused = true
  end
end

local sf = {
  locale = function() return locale end,
  clock = function() return state.clock_ms end,
  sleep = function(ms)
    state.clock_ms = state.clock_ms + (tonumber(ms) or 0)
    pump_main_looper()
  end,
  message = function(text) state.messages[#state.messages + 1] = text end,
  log = {
    info = function(...)
      local parts = {}
      for i = 1, select('#', ...) do parts[i] = tostring(select(i, ...)) end
      io.stderr:write('[flyclip.lua info] ', table.concat(parts, ' '), '\n')
    end,
    warn = function(...)
      local parts = {}
      for i = 1, select('#', ...) do parts[i] = tostring(select(i, ...)) end
      io.stderr:write('[flyclip.lua warn] ', table.concat(parts, ' '), '\n')
    end,
  },
  settings = { get = function(key) return settings[key] end },
  clipboard = {
    -- Emulate Android 10+ background block: getPrimaryClip() returns nil unless a SandFly overlay has window focus.
    get = function()
      if state.active_overlay and state.active_overlay._focused then
        return state.clipboard
      end
      return nil
    end,
    set = function(text) state.clipboard = text end,
  },
  commands = {},
}
sf.onCommand = function(id, fn) sf.commands[id] = fn end

local Base64Class = {
  DEFAULT = 0,
  NO_WRAP = 2,
  decode = function(_, str, _) return { _bytes = b64_decode(str) } end,
  encodeToString = function(_, arr, a, b, c)
    if c ~= nil then
      return b64_encode(arr._bytes:sub(a + 1, a + b))
    end
    return b64_encode(arr._bytes)
  end,
}

local ByteBufferClass = {
  wrap = function(_, arr)
    local bytes, pos = arr._bytes, 1
    return {
      _bytes = bytes,
      hasRemaining = function() return pos <= #bytes end,
      _drain = function()
        local chunk = bytes:sub(pos)
        pos = #bytes + 1
        return chunk
      end,
    }
  end,
  allocate = function(_, cap)
    local buf = { _bytes = '', _cap = cap }
    function buf:clear() self._bytes = '' end
    function buf:array() return { _bytes = self._bytes } end
    function buf:arrayOffset() return 0 end
    return buf
  end,
}

local InetSocketAddressClass = { _tag = 'InetSocketAddress' }

local SocketChannelClass = {
  open = function()
    local ch = { _sent = {}, _resp = nil, _resp_pos = 1 }
    function ch:configureBlocking(flag)
      assert(flag == false, 'SocketChannel must be non-blocking')
    end
    function ch:connect(addr)
      self._host, self._port = addr.host, addr.port
      return false
    end
    function ch:finishConnect() return true end
    function ch:write(wbuf)
      local chunk = wbuf._drain()
      self._sent[#self._sent + 1] = chunk
      if not wbuf:hasRemaining() then
        self._resp = relay_frame(self._host, self._port, table.concat(self._sent))
        self._resp_pos = 1
      end
      return #chunk
    end
    function ch:read(rbuf)
      local resp = self._resp or ''
      if self._resp_pos > #resp then return -1 end
      local piece = resp:sub(self._resp_pos, self._resp_pos + rbuf._cap - 1)
      self._resp_pos = self._resp_pos + #piece
      rbuf._bytes = piece
      return #piece
    end
    function ch:close() end
    return ch
  end,
}

local LooperClass = { _main = { _tag = 'MainLooper' }, getMainLooper = function(self) return self._main end }
local HandlerClass = { _tag = 'Handler' }
local ViewClass = { _tag = 'View', IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS = 4 }
local PixelFormatClass = { TRANSLUCENT = -3 }
local LayoutParamsClass = {
  _tag = 'LayoutParams',
  TYPE_ACCESSIBILITY_OVERLAY = 2032,
  FLAG_NOT_FOCUSABLE = 0x00000008,
  FLAG_NOT_TOUCHABLE = 0x00000010,
  FLAG_NOT_TOUCH_MODAL = 0x00000020,
  FLAG_ALT_FOCUSABLE_IM = 0x00020000,
  SOFT_INPUT_STATE_UNCHANGED = 1,
  SOFT_INPUT_STATE_ALWAYS_HIDDEN = 3,
}
local WindowManagerObj = {
  addView = function(_, view, params)
    assert(params.type == 2032, 'overlay must be TYPE_ACCESSIBILITY_OVERLAY')
    assert((params.flags & 0x00000008) == 0, 'overlay must not set FLAG_NOT_FOCUSABLE')
    view._focused = false
    state.active_overlay = view
  end,
  updateViewLayout = function(_, view, _)
    assert(state.active_overlay == view, 'updateViewLayout on inactive view')
  end,
  removeView = function(_, view)
    if state.active_overlay == view then
      view._focused = false
      state.active_overlay = nil
    end
  end,
}
local ServiceObj = {
  getSystemService = function(_, svc)
    assert(svc == 'window', 'unexpected getSystemService')
    return WindowManagerObj
  end,
}
local SandFlyServiceClass = { getInstance = function() return ServiceObj end }
local StandardCharsetsClass = { UTF_8 = 'UTF-8' }
local ClipboardHistoryClass = {
  entries = function() return { size = function() return 0 end } end,
}

local java = {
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
    if name == 'java.nio.charset.StandardCharsets' then return StandardCharsetsClass end
    if name == 'io.github.aaron_gh.sandfly.screenreader.SandFlyService' then return SandFlyServiceClass end
    if name == 'io.github.aaron_gh.sandfly.utils.ClipboardHistory' then return ClipboardHistoryClass end
    error('ClassNotFoundException: ' .. tostring(name))
  end,
  new = function(cls, a, b)
    if cls == InetSocketAddressClass then
      assert(math.type(b) == 'integer', 'port must be integer')
      return { host = a, port = b, isUnresolved = function() return false end }
    elseif cls == HandlerClass then
      return {
        post = function(_, runnable)
          main_queue[#main_queue + 1] = runnable
          return true
        end,
      }
    elseif cls == ViewClass then
      local v = { _focused = false }
      function v:setAlpha(_) end
      function v:setImportantForAccessibility(_) end
      function v:hasWindowFocus() return self._focused == true end
      return v
    elseif cls == LayoutParamsClass then
      return { type = 0, flags = 0, format = 0, width = 0, height = 0, softInputMode = 0 }
    end
    error('unexpected java.new class')
  end,
  proxy = function(iface, impl)
    assert(iface == 'java.lang.Runnable', 'unexpected java.proxy interface')
    return impl
  end,
}

local env = {
  assert = assert, error = error, ipairs = ipairs, next = next, pairs = pairs,
  pcall = pcall, xpcall = xpcall, select = select, tonumber = tonumber,
  tostring = tostring, type = type, string = string, table = table,
  math = math, utf8 = utf8, coroutine = coroutine,
  os = { time = os.time, clock = os.clock, date = os.date, difftime = os.difftime },
  json = json,
  sf = sf,
  java = java,
}

local chunk = assert(load(source, '@flyclip.lua', 't', env))
chunk()
assert(sf.commands.send_to_pc, 'plugin did not register send_to_pc')
assert(sf.commands.get_from_pc, 'plugin did not register get_from_pc')

send_line('READY')

for line in io.stdin:lines() do
  local cmd, arg1 = line:match('^(%u+)%s*(%S*)%s*$')
  if cmd == 'QUIT' then
    break
  elseif cmd == 'SEND' or cmd == 'GET' then
    state.clipboard = wire_decode(arg1)
    state.messages = {}
    if cmd == 'SEND' then
      sf.commands.send_to_pc()
    else
      sf.commands.get_from_pc()
    end
    assert(state.active_overlay == nil, 'overlay view leaked after command')
    send_line('DONE', wire_encode(table.concat(state.messages, ' | ')), wire_encode(state.clipboard))
  else
    error('bridge: unknown command line: ' .. line)
  end
end
