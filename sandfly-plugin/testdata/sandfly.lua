-- A phone with the SandFly screen reader, as flyclip.lua sees it: the Lua functions that SandFly
-- allows, json, sf, and java with the Android classes. It is the only emulation of SandFly in the
-- tests: plugin_test.lua connects it to an imaginary PC, e2e/testdata/sandfly_bridge.lua to the real
-- FlyClip.exe.
--
-- On a new phone everything works. To make something fail, a test replaces a function of the phone,
-- for example phone.sf.clipboard.get or phone.window_manager.addView.
--
-- The phone refuses what the plugin must not do, and after every command it checks that nothing is
-- left behind. A check that is missing here is missing in both suites.

local M = {}

local here = debug.getinfo(1, 'S').source:match('^@(.*[/\\])') or ''
local crypto = dofile(here .. 'java_crypto.lua')
M.crypto = crypto

function M.read_file(path)
  local file = assert(io.open(path, 'rb'))
  local data = file:read('a')
  file:close()
  return data
end

---------------------------------------------------------------------------------------------------
-- json: minimal RFC 8259, with the behavior of SandFly's prelude.lua

local json = {}
M.json = json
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
-- The manifest

-- Reads `local manifest = { ... }` as SandFly does, without running the plugin: in an empty
-- environment, so nothing in it can be called or looked up.
function M.manifest(source)
  local s = assert(source:find('local manifest = {', 1, true), 'manifest not found')
  local i = source:find('{', s, true)
  local depth = 0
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
        local chunk, err = load(source:sub(s, i) .. '\nreturn manifest', '@manifest', 't', {})
        return assert(chunk, 'manifest failed static load: ' .. tostring(err))()
      end
    end
    i = i + 1
  end
  error('manifest closing brace not found')
end

---------------------------------------------------------------------------------------------------
-- The phone

local SANDFLY = 'io.github.aaron_gh.sandfly.screenreader.'
local SOCKET_BUFFER_BYTES = 65536

-- 12 bytes that are different every time, also when the tests run again.
local randoms_made = 0
local function random_bytes()
  randoms_made = randoms_made + 1
  return ('>i8I4'):pack(math.random(0), randoms_made)
end

-- Options, all but `connect` optional:
--   connect(host, port)  makes a connection to the PC, a table with four functions:
--                          connected()  whether the connection is there by now
--                          send(bytes)  returns how many of the bytes it took
--                          receive()    returns the bytes that have come, '' for none yet and nil
--                                       when the PC has closed the connection
--                          close()
--   settings             what the user typed in the settings; the rest are the manifest's defaults
--   language, locale     what sf.language and sf.locale return
--   clipboard            the text on the phone
--   background_clipboard_blocked  true for Android 10+: only a window with the focus can read it
--   focused_field        the field with the cursor: { editable = bool }
--   random()             returns 12 bytes for java.security.SecureRandom
--   on_log(level, line)  is called for every line of the plugin's log
function M.new_phone(options)
  local phone = {
    settings = options.settings or {},
    clipboard = options.clipboard,
    clipboard_set_calls = {},
    messages = {}, -- everything spoken
    logs = {}, -- warnings
    info_logs = {},
    sleeps = {},
    clock_ms = 1000,
    commands = {},
    opened_sockets = 0,
    closed_sockets = 0,
    last_host = nil,
    last_port = nil,
    nf_acquired = 0,
    nf_released = 0,
    overlay_added = 0,
    overlay_updated = 0,
    overlay_removed = 0,
    overlay_params = nil,
    active_overlay = nil,
    input_focused_calls = 0,
    perform_calls = {},
    sleeps_at_clipboard_set = nil,
    mistakes = {}, -- what the plugin did, but must not
  }

  -- Every mistake is kept as well as raised, since the plugin may catch the error.
  local function check(ok, mistake)
    if not ok then
      phone.mistakes[#phone.mistakes + 1] = mistake
      error(mistake, 0)
    end
  end

  -- Whether the overlay has window focus when the main thread looks at it for the nth time.
  function phone.overlay_gets_focus(_) return true end

  -- Whether the phone finds the PC by this name or address.
  function phone.resolves(_) return true end

  -- Whether the field with the cursor does an action, such as 'paste'.
  function phone.field_performs(_) return true end

  -- Android's main thread runs while the plugin sleeps.
  local main_queue = {}
  function phone.pump_main_looper()
    while #main_queue > 0 do
      table.remove(main_queue, 1):run()
    end
    local view = phone.active_overlay
    if view then
      view._looks = view._looks + 1
      view._focused = phone.overlay_gets_focus(view._looks)
    end
  end

  -------------------------------------------------------------------------------------------------
  -- sf

  local function log_to(lines, level)
    return function(...)
      local parts = {}
      for i = 1, select('#', ...) do
        parts[i] = tostring((select(i, ...)))
      end
      local line = table.concat(parts, ' ')
      lines[#lines + 1] = line
      if options.on_log then
        options.on_log(level, line)
      end
    end
  end

  -- Whatever a command did, nothing of it may stay on the phone.
  local function check_after(command)
    local function expect(ok, mistake)
      if not ok then
        error(command .. ': ' .. mistake .. '\nspoken: ' .. table.concat(phone.messages, ' | ')
          .. '\nwarnings: ' .. table.concat(phone.logs, '\n  '), 0)
      end
    end
    expect(#phone.mistakes == 0, table.concat(phone.mistakes, '; '))
    expect(phone.overlay_updated == 0, 'overlay must not change once shown')
    expect(phone.active_overlay == nil, 'overlay left on the screen')
    expect(phone.overlay_removed == phone.overlay_added, 'overlay must be removed as often as added')
    expect(phone.closed_sockets == phone.opened_sockets, 'every connection must be closed once')
    expect(phone.nf_released == phone.nf_acquired, 'NetworkForeground must be released once')
  end

  local running = 0
  phone.sf = {
    language = function() return options.language end,
    locale = function() return options.locale or 'en-US' end,
    clock = function() return phone.clock_ms end,
    sleep = function(ms)
      check(type(ms) == 'number', 'sf.sleep needs milliseconds')
      phone.sleeps[#phone.sleeps + 1] = ms
      phone.clock_ms = phone.clock_ms + ms
      phone.pump_main_looper()
    end,
    message = function(text) phone.messages[#phone.messages + 1] = text end,
    log = { info = log_to(phone.info_logs, 'info'), warn = log_to(phone.logs, 'warn') },
    settings = { get = function(key) return phone.settings[key] end },
    clipboard = {
      get = function()
        local focused = phone.active_overlay and phone.active_overlay._focused
        if options.background_clipboard_blocked and not focused then
          return nil
        end
        return phone.clipboard
      end,
      set = function(text)
        phone.clipboard = text
        phone.clipboard_set_calls[#phone.clipboard_set_calls + 1] = text
        phone.sleeps_at_clipboard_set = #phone.sleeps
      end,
    },
    screen = {
      inputFocused = function()
        phone.input_focused_calls = phone.input_focused_calls + 1
        if not options.focused_field then
          return nil
        end
        local item = { editable = options.focused_field.editable, focused = true }
        function item:perform(action, args)
          phone.perform_calls[#phone.perform_calls + 1] = {
            action = action,
            args = args,
            clipboard = phone.clipboard,
            sleeps_before = #phone.sleeps,
          }
          return phone.field_performs(action)
        end
        return item
      end,
    },
    onCommand = function(id, handler)
      phone.commands[id] = function()
        running = running + 1
        handler()
        running = running - 1
        if running == 0 then -- not for a command that was started during another one
          check_after(id)
        end
      end
    end,
  }

  -------------------------------------------------------------------------------------------------
  -- java: encryption, the connection to the PC

  local classes, new_crypto, luaify = crypto.java_classes(options.random or random_bytes)
  local constructors = {}
  phone.classes = classes -- by their full names; false for one that this SandFly does not have

  local InetSocketAddress = {}
  classes['java.net.InetSocketAddress'] = InetSocketAddress
  constructors[InetSocketAddress] = function(host, port)
    check(math.type(port) == 'integer', 'port passed to InetSocketAddress must be integer')
    return {
      host = host,
      port = port,
      isUnresolved = function() return not phone.resolves(host) end,
    }
  end

  classes['java.nio.channels.SocketChannel'] = {
    open = function()
      phone.opened_sockets = phone.opened_sockets + 1
      local channel = {}
      local blocking = true
      local connection = nil
      local incoming = ''

      function channel:configureBlocking(flag)
        blocking = flag
      end

      function channel:connect(address)
        check(blocking == false, 'SocketChannel must be non-blocking')
        phone.last_host, phone.last_port = address.host, address.port
        connection = options.connect(address.host, address.port)
        return false
      end

      function channel:finishConnect()
        return connection.connected()
      end

      function channel:write(buffer)
        local count = connection.send(luaify(buffer):sub(1, SOCKET_BUFFER_BYTES))
        buffer:take(count)
        return count
      end

      function channel:read(buffer)
        if incoming == '' then
          local bytes = connection.receive()
          if not bytes then
            return -1
          end
          incoming = bytes
        end
        local rest = buffer:fill(incoming)
        local count = #incoming - #rest
        incoming = rest
        return count
      end

      function channel:close()
        phone.closed_sockets = phone.closed_sockets + 1
        if connection then
          connection.close()
        end
      end

      return channel
    end,
  }

  classes[SANDFLY .. 'network.NetworkForeground'] = {
    acquire = function()
      phone.nf_acquired = phone.nf_acquired + 1
      return {
        release = function() phone.nf_released = phone.nf_released + 1 end,
      }
    end,
  }

  -------------------------------------------------------------------------------------------------
  -- java: the overlay

  local main_looper = {}
  classes['android.os.Looper'] = { getMainLooper = function() return main_looper end }

  local Handler = {}
  classes['android.os.Handler'] = Handler
  constructors[Handler] = function(looper)
    check(looper == main_looper, 'Handler must bind to main Looper')
    return {
      post = function(_, runnable)
        main_queue[#main_queue + 1] = runnable
        return true
      end,
    }
  end

  local LayoutParams = {
    TYPE_ACCESSIBILITY_OVERLAY = 2032,
    FLAG_NOT_FOCUSABLE = 0x00000008,
    FLAG_NOT_TOUCHABLE = 0x00000010,
    FLAG_NOT_TOUCH_MODAL = 0x00000020,
    FLAG_ALT_FOCUSABLE_IM = 0x00020000,
    SOFT_INPUT_STATE_UNCHANGED = 1,
  }
  classes['android.view.WindowManager$LayoutParams'] = LayoutParams
  constructors[LayoutParams] = function()
    return { type = 0, flags = 0, format = 0, width = 0, height = 0, softInputMode = 0 }
  end
  classes['android.graphics.PixelFormat'] = { TRANSLUCENT = -3 }

  phone.window_manager = {
    -- The numbers are Android's own, so that a wrong constant above does not go unnoticed.
    addView = function(_, view, params)
      check(params.type == 2032, 'overlay must use TYPE_ACCESSIBILITY_OVERLAY')
      check((params.flags & 0x00000008) == 0, 'overlay must not set FLAG_NOT_FOCUSABLE')
      check((params.flags & 0x00020000) ~= 0, 'overlay must set FLAG_ALT_FOCUSABLE_IM')
      check(params.width >= 1 and params.height >= 1, 'overlay must have non-zero size')
      check(view._alpha == 0, 'overlay must be invisible')
      check(view._accessibility == 4, 'overlay must be hidden from SandFly')
      phone.overlay_params = {}
      for name, value in pairs(params) do
        phone.overlay_params[name] = value
      end
      view._looks = 0
      phone.overlay_added = phone.overlay_added + 1
      phone.active_overlay = view
    end,
    updateViewLayout = function()
      phone.overlay_updated = phone.overlay_updated + 1
    end,
    removeView = function(_, view)
      if phone.active_overlay == view then
        view._focused = false
        phone.active_overlay = nil
      end
      phone.overlay_removed = phone.overlay_removed + 1
    end,
  }
  local service = {
    getSystemService = function(_, name)
      check(name == 'window', 'unexpected getSystemService: ' .. tostring(name))
      return phone.window_manager
    end,
  }
  classes[SANDFLY .. 'SandFlyService'] = { getInstance = function() return service end }

  local View = { IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS = 4 }
  classes['android.view.View'] = View
  constructors[View] = function(context)
    check(context == service, 'View must be constructed with SandFlyService')
    local view = { _focused = false }
    function view:setAlpha(alpha) self._alpha = alpha end
    function view:setImportantForAccessibility(mode) self._accessibility = mode end
    function view:hasWindowFocus() return self._focused end
    return view
  end

  phone.java = {
    import = function(name)
      local class = classes[name]
      if class == false then
        error('java.lang.ClassNotFoundException: ' .. name, 0)
      end
      check(class, 'unexpected java.import: ' .. tostring(name))
      return class
    end,
    new = function(class, ...)
      local construct = constructors[class]
      if construct then
        return construct(...)
      end
      return new_crypto(class, ...)
    end,
    luaify = luaify,
    proxy = function(interface, implementation)
      check(interface == 'java.lang.Runnable', 'unexpected java.proxy interface: ' .. tostring(interface))
      return implementation
    end,
  }

  -- Loads the plugin, as SandFly does before a command.
  function phone.load(source)
    local manifest = M.manifest(source)
    for _, setting in ipairs(manifest.settings) do
      if phone.settings[setting.key] == nil then
        phone.settings[setting.key] = setting.default
      end
    end
    -- What is not here SandFly does not allow.
    local env = {
      assert = assert, error = error, ipairs = ipairs, next = next, pairs = pairs,
      pcall = pcall, xpcall = xpcall, select = select, tonumber = tonumber,
      tostring = tostring, type = type, string = string, table = table,
      math = math, utf8 = utf8, coroutine = coroutine,
      os = { time = os.time, clock = os.clock, date = os.date, difftime = os.difftime },
      json = json,
      sf = phone.sf,
      java = phone.java,
    }
    local chunk, err = load(source, '@flyclip.lua', 't', env)
    assert(chunk, 'failed to load flyclip.lua: ' .. tostring(err))
    chunk()
    for _, command in ipairs(manifest.commands) do
      assert(phone.commands[command.id], 'plugin did not register ' .. command.id)
    end
  end

  return phone
end

return M
