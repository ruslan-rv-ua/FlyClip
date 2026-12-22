-- SandFly bridge for FlyClip end-to-end tests: connects a (personalized) flyclip.lua to the real
-- FlyClip.exe.
--
-- The plugin runs on the phone from sandfly-plugin/testdata/sandfly.lua. The bridge opens no sockets
-- itself: every complete line that the plugin sends is relayed over stdio to the Go test, which
-- forwards the exact bytes to FlyClip.exe and returns its answer.
--
-- Settings are taken from the plugin manifest defaults, exactly like SandFly does right after import.
--
-- Stdio protocol (one line per message, base64 payloads, "-" means empty):
--   Lua -> Go  : READY                          plugin loaded with manifest default settings
--   Go  -> Lua : SEND <b64 android clipboard>   run send_to_pc with this Android clipboard
--   Go  -> Lua : SENDNOFOCUS <b64 android clipboard>  the same, but the overlay never gets window focus
--   Go  -> Lua : GET <b64 android clipboard>    run get_from_pc starting from this Android clipboard
--   Go  -> Lua : QUIT
--   Lua -> Go  : FRAME <host> <port> <b64 frame>   on the same connection until CLOSE
--   Go  -> Lua : RESP <b64 response bytes>
--   Lua -> Go  : CLOSE                         the plugin closed the connection
--   Lua -> Go  : DONE <b64 spoken message> <b64 android clipboard>

local plugin_path = assert(arg[1], 'usage: lua sandfly_bridge.lua <path/to/flyclip.lua> [locale]')
local locale = arg[2] or 'uk-UA'

local here = arg[0]:match('^.*[/\\]') or ''
local sandfly = dofile(here .. '../../sandfly-plugin/testdata/sandfly.lua')

---------------------------------------------------------------------------------------------------
-- Stdio relay

local function wire_encode(s)
  if s == nil or s == '' then return '-' end
  return sandfly.crypto.base64_encode(s)
end

local function wire_decode(s)
  if s == nil or s == '-' or s == '' then return '' end
  return assert(sandfly.crypto.base64_decode(s), 'bridge: bad base64 on stdin')
end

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

-- The connection to FlyClip.exe, for sandfly.new_phone.
local function connect(host, port)
  local outgoing, incoming = '', ''
  local relayed = false
  return {
    connected = function() return true end,
    send = function(bytes)
      outgoing = outgoing .. bytes
      if outgoing:sub(-1) == '\n' then
        incoming = relay_frame(host, port, outgoing)
        outgoing = ''
        relayed = true
      end
      return #bytes
    end,
    receive = function()
      local bytes = incoming
      incoming = ''
      return bytes
    end,
    close = function()
      if relayed then send_line('CLOSE') end
    end,
  }
end

---------------------------------------------------------------------------------------------------
-- Commands from the Go test

local focus_blocked = false
local phone = sandfly.new_phone({
  locale = locale,
  background_clipboard_blocked = true,
  connect = connect,
  on_log = function(level, line)
    io.stderr:write('[flyclip.lua ', level, '] ', line, '\n')
  end,
})
function phone.overlay_gets_focus() return not focus_blocked end

phone.load(sandfly.read_file(plugin_path))
send_line('READY')

for line in io.stdin:lines() do
  local cmd, arg1 = line:match('^(%u+)%s*(%S*)%s*$')
  if cmd == 'QUIT' then
    break
  elseif cmd == 'SEND' or cmd == 'SENDNOFOCUS' or cmd == 'GET' then
    phone.clipboard = wire_decode(arg1)
    phone.messages = {}
    focus_blocked = cmd == 'SENDNOFOCUS'
    if cmd == 'GET' then
      phone.commands.get_from_pc()
    else
      phone.commands.send_to_pc()
    end
    send_line('DONE', wire_encode(table.concat(phone.messages, ' | ')), wire_encode(phone.clipboard))
  else
    error('bridge: unknown command line: ' .. line)
  end
end
