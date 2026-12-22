-- Stand-ins for the Java classes that flyclip.lua encrypts with, for tests on a PC without Java.
-- They really encrypt, and refuse everything that LuaJava or Java would refuse. exchange_vector.txt
-- checks the encryption itself: it was made with another program.

local M = {}

---------------------------------------------------------------------------------------------------
-- Base64

local B64 = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/'
local B64_PAIR, B64_VALUE = {}, {}
for i = 0, 63 do
  B64_VALUE[B64:byte(i + 1)] = i
  for j = 0, 63 do
    B64_PAIR[i << 6 | j] = B64:sub(i + 1, i + 1) .. B64:sub(j + 1, j + 1)
  end
end

function M.base64_encode(bytes)
  local out = {}
  local padding = -#bytes % 3
  bytes = bytes .. ('\0'):rep(padding)
  for i = 1, #bytes, 3 do
    local a, b, c = bytes:byte(i, i + 2)
    local n = a << 16 | b << 8 | c
    out[#out + 1] = B64_PAIR[n >> 12] .. B64_PAIR[n & 0xFFF]
  end
  local text = table.concat(out)
  return text:sub(1, #text - padding) .. ('='):rep(padding)
end

-- Returns nil if the text is not Base64.
function M.base64_decode(text)
  local digits, padding = text:match('^([A-Za-z0-9+/]*)(=*)$')
  if not digits or #text % 4 ~= 0 or #padding > 2 then
    return nil
  end
  digits = digits .. ('A'):rep(#padding)
  local out = {}
  for i = 1, #digits, 4 do
    local a, b, c, d = digits:byte(i, i + 3)
    local n = B64_VALUE[a] << 18 | B64_VALUE[b] << 12 | B64_VALUE[c] << 6 | B64_VALUE[d]
    out[#out + 1] = string.char(n >> 16, n >> 8 & 255, n & 255)
  end
  local bytes = table.concat(out)
  return bytes:sub(1, #bytes - #padding)
end

---------------------------------------------------------------------------------------------------
-- SHA-256 (FIPS 180-4)

local SHA_H0 = {
  0x6A09E667, 0xBB67AE85, 0x3C6EF372, 0xA54FF53A, 0x510E527F, 0x9B05688C, 0x1F83D9AB, 0x5BE0CD19,
}
local SHA_K = {
  0x428A2F98, 0x71374491, 0xB5C0FBCF, 0xE9B5DBA5, 0x3956C25B, 0x59F111F1, 0x923F82A4, 0xAB1C5ED5,
  0xD807AA98, 0x12835B01, 0x243185BE, 0x550C7DC3, 0x72BE5D74, 0x80DEB1FE, 0x9BDC06A7, 0xC19BF174,
  0xE49B69C1, 0xEFBE4786, 0x0FC19DC6, 0x240CA1CC, 0x2DE92C6F, 0x4A7484AA, 0x5CB0A9DC, 0x76F988DA,
  0x983E5152, 0xA831C66D, 0xB00327C8, 0xBF597FC7, 0xC6E00BF3, 0xD5A79147, 0x06CA6351, 0x14292967,
  0x27B70A85, 0x2E1B2138, 0x4D2C6DFC, 0x53380D13, 0x650A7354, 0x766A0ABB, 0x81C2C92E, 0x92722C85,
  0xA2BFE8A1, 0xA81A664B, 0xC24B8B70, 0xC76C51A3, 0xD192E819, 0xD6990624, 0xF40E3585, 0x106AA070,
  0x19A4C116, 0x1E376C08, 0x2748774C, 0x34B0BCB5, 0x391C0CB3, 0x4ED8AA4A, 0x5B9CCA4F, 0x682E6FF3,
  0x748F82EE, 0x78A5636F, 0x84C87814, 0x8CC70208, 0x90BEFFFA, 0xA4506CEB, 0xBEF9A3F7, 0xC67178F2,
}

function M.sha256(message)
  local function rotate(x, n)
    return (x >> n | x << 32 - n) & 0xFFFFFFFF
  end
  local h = { table.unpack(SHA_H0) }
  local padded = message .. '\128' .. ('\0'):rep((55 - #message) % 64) .. ('>I8'):pack(#message * 8)
  for block = 1, #padded, 64 do
    local w = { ('>' .. ('I4'):rep(16)):unpack(padded, block) }
    for i = 17, 64 do
      local x, y = w[i - 15], w[i - 2]
      local s0 = rotate(x, 7) ~ rotate(x, 18) ~ x >> 3
      local s1 = rotate(y, 17) ~ rotate(y, 19) ~ y >> 10
      w[i] = w[i - 16] + s0 + w[i - 7] + s1 & 0xFFFFFFFF
    end
    local a, b, c, d, e, f, g, k = table.unpack(h)
    for i = 1, 64 do
      local t1 = k + (rotate(e, 6) ~ rotate(e, 11) ~ rotate(e, 25)) + (e & f ~ ~e & g) + SHA_K[i] + w[i]
      local t2 = (rotate(a, 2) ~ rotate(a, 13) ~ rotate(a, 22)) + (a & b ~ a & c ~ b & c)
      a, b, c, d, e, f, g, k = t1 + t2 & 0xFFFFFFFF, a, b, c, d + t1 & 0xFFFFFFFF, e, f, g
    end
    for i, value in ipairs({ a, b, c, d, e, f, g, k }) do
      h[i] = h[i] + value & 0xFFFFFFFF
    end
  end
  return ('>I4I4I4I4I4I4I4I4'):pack(table.unpack(h, 1, 8))
end

---------------------------------------------------------------------------------------------------
-- AES-256 in Galois/Counter Mode (FIPS 197, NIST SP 800-38D)

local SBOX, T0, T1, T2, T3 = {}, {}, {}, {}, {}
do
  local function double(x)
    return (x << 1 ~ (x >> 7) * 0x11B) & 0xFF
  end
  local power, log = {}, {}
  local x = 1
  for i = 0, 254 do
    power[i], log[x] = x, i
    x = x ~ double(x) -- times 3, a generator of the field
  end
  for i = 0, 255 do
    local inverse = i > 0 and power[(255 - log[i]) % 255] or 0
    local s = 0x63
    for shift = 0, 4 do
      s = s ~ inverse << shift ~ inverse >> 8 - shift
    end
    s = s & 0xFF
    SBOX[i] = s
    local t = double(s) << 24 | s << 16 | s << 8 | double(s) ~ s
    T0[i] = t
    T1[i] = (t >> 8 | t << 24) & 0xFFFFFFFF
    T2[i] = (t >> 16 | t << 16) & 0xFFFFFFFF
    T3[i] = (t >> 24 | t << 8) & 0xFFFFFFFF
  end
end

-- The 60 round keys of AES-256.
local function expand_key(key)
  local function substitute(x)
    return SBOX[x >> 24] << 24 | SBOX[x >> 16 & 255] << 16 | SBOX[x >> 8 & 255] << 8 | SBOX[x & 255]
  end
  local w = { ('>I4I4I4I4I4I4I4I4'):unpack(key) }
  w[9] = nil
  local constant = 1
  for i = 9, 60 do
    local x = w[i - 1]
    if i % 8 == 1 then
      x = substitute((x << 8 | x >> 24) & 0xFFFFFFFF) ~ constant << 24
      constant = constant << 1
    elseif i % 8 == 5 then
      x = substitute(x)
    end
    w[i] = w[i - 8] ~ x
  end
  return w
end

local function encrypt_block(w, a, b, c, d)
  a, b, c, d = a ~ w[1], b ~ w[2], c ~ w[3], d ~ w[4]
  for i = 5, 53, 4 do
    a, b, c, d =
      T0[a >> 24] ~ T1[b >> 16 & 255] ~ T2[c >> 8 & 255] ~ T3[d & 255] ~ w[i],
      T0[b >> 24] ~ T1[c >> 16 & 255] ~ T2[d >> 8 & 255] ~ T3[a & 255] ~ w[i + 1],
      T0[c >> 24] ~ T1[d >> 16 & 255] ~ T2[a >> 8 & 255] ~ T3[b & 255] ~ w[i + 2],
      T0[d >> 24] ~ T1[a >> 16 & 255] ~ T2[b >> 8 & 255] ~ T3[c & 255] ~ w[i + 3]
  end
  local S = SBOX
  return
    (S[a >> 24] << 24 | S[b >> 16 & 255] << 16 | S[c >> 8 & 255] << 8 | S[d & 255]) ~ w[57],
    (S[b >> 24] << 24 | S[c >> 16 & 255] << 16 | S[d >> 8 & 255] << 8 | S[a & 255]) ~ w[58],
    (S[c >> 24] << 24 | S[d >> 16 & 255] << 16 | S[a >> 8 & 255] << 8 | S[b & 255]) ~ w[59],
    (S[d >> 24] << 24 | S[a >> 16 & 255] << 16 | S[b >> 8 & 255] << 8 | S[c & 255]) ~ w[60]
end

local function pad16(bytes)
  return bytes .. ('\0'):rep(-#bytes % 16)
end

-- GHASH(h, data), where h and the result are two 64-bit halves. A block is taken byte by byte, with
-- the products of h and every possible byte prepared in tables.
local function ghash(h_high, h_low, data)
  local function times_x(high, low)
    local carry = low & 1
    return high >> 1 ~ carry * (0xE1 << 56), low >> 1 | high << 63
  end
  local high_of, low_of, reduced = { [0] = 0 }, { [0] = 0 }, {}
  local bit = 128
  local high, low = h_high, h_low
  while bit > 0 do
    high_of[bit], low_of[bit] = high, low
    high, low = times_x(high, low)
    bit = bit >> 1
  end
  for i = 1, 255 do
    local lowest = i & -i
    high_of[i] = high_of[i ~ lowest] ~ high_of[lowest]
    low_of[i] = low_of[i ~ lowest] ~ low_of[lowest]
  end
  for i = 0, 255 do
    local r_high, r_low = 0, i
    for _ = 1, 8 do
      r_high, r_low = times_x(r_high, r_low)
    end
    reduced[i] = r_high
  end

  local y_high, y_low = 0, 0
  for i = 1, #data, 16 do
    local x_high, x_low = ('>i8i8'):unpack(data, i)
    x_high, x_low = x_high ~ y_high, x_low ~ y_low
    y_high, y_low = 0, 0
    for shift = 0, 56, 8 do
      local byte = x_low >> shift & 255
      y_high, y_low = y_high >> 8 ~ reduced[y_low & 255] ~ high_of[byte], (y_low >> 8 | y_high << 56) ~ low_of[byte]
    end
    for shift = 0, 56, 8 do
      local byte = x_high >> shift & 255
      y_high, y_low = y_high >> 8 ~ reduced[y_low & 255] ~ high_of[byte], (y_low >> 8 | y_high << 56) ~ low_of[byte]
    end
  end
  return y_high, y_low
end

-- Encrypts or decrypts data, which is the same thing in counter mode, and returns the function that
-- makes the tag for the additional data and the ciphertext.
local function gcm(key, nonce, data)
  assert(#key == 32 and #nonce == 12, 'AES-256-GCM needs a 32-byte key and a 12-byte nonce')
  local w = expand_key(key)
  local n1, n2, n3 = ('>I4I4I4'):unpack(nonce)
  local padded = pad16(data)
  local out = {}
  for i = 1, #padded, 16 do
    local a, b, c, d = encrypt_block(w, n1, n2, n3, #out + 2)
    local x, y = ('>i8i8'):unpack(padded, i)
    out[#out + 1] = ('>i8i8'):pack(x ~ (a << 32 | b), y ~ (c << 32 | d))
  end
  local function tag(aad, ciphertext)
    local a, b, c, d = encrypt_block(w, 0, 0, 0, 0)
    local lengths = ('>I8I8'):pack(#aad * 8, #ciphertext * 8)
    local high, low = ghash(a << 32 | b, c << 32 | d, pad16(aad) .. pad16(ciphertext) .. lengths)
    a, b, c, d = encrypt_block(w, n1, n2, n3, 1)
    return ('>i8i8'):pack(high ~ (a << 32 | b), low ~ (c << 32 | d))
  end
  return table.concat(out):sub(1, #data), tag
end

-- Returns the ciphertext with the 16-byte tag after it.
function M.gcm_seal(key, nonce, aad, plaintext)
  local ciphertext, tag = gcm(key, nonce, plaintext)
  return ciphertext .. tag(aad, ciphertext)
end

-- Returns the plaintext, or nil if the tag does not fit.
function M.gcm_open(key, nonce, aad, sealed)
  if #sealed < 16 then
    return nil
  end
  local ciphertext = sealed:sub(1, -17)
  local plaintext, tag = gcm(key, nonce, ciphertext)
  return tag(aad, ciphertext) == sealed:sub(-16) and plaintext or nil
end

---------------------------------------------------------------------------------------------------
-- Java. A Java array is a table with its contents in `bytes`; LuaJava gives arrays the # operator.

local JavaBytes = { __len = function(array) return #array.bytes end }

function M.java_bytes(bytes)
  return setmetatable({ bytes = bytes }, JavaBytes)
end

local function check_java_bytes(value, method)
  if getmetatable(value) ~= JavaBytes then
    error('no matching method found: ' .. method .. ' needs a byte[], got a ' .. type(value), 3)
  end
end

local function check_range(array, offset, length)
  if offset < 0 or length < 0 or offset + length > #array then
    error('java.lang.IllegalArgumentException: offset ' .. offset .. ', length ' .. length .. ' of ' .. #array, 3)
  end
end

-- A java.nio.ByteBuffer. `take` and `fill` are for the test's own socket.
local ByteBuffer = {}
ByteBuffer.__index = ByteBuffer

local function new_buffer(array)
  return setmetatable({ backing = array, position = 0, limit = #array }, ByteBuffer)
end

function ByteBuffer:put(source)
  local bytes = source
  if type(source) ~= 'string' then -- LuaJava turns a Lua string into a ByteBuffer with its bytes
    check_java_bytes(source, 'ByteBuffer.put')
    bytes = source.bytes
  end
  if #bytes > self.limit - self.position then
    error('java.nio.BufferOverflowException', 2)
  end
  local old = self.backing.bytes
  self.backing.bytes = old:sub(1, self.position) .. bytes .. old:sub(self.position + #bytes + 1)
  self.position = self.position + #bytes
  return self
end

function ByteBuffer:array() return self.backing end
function ByteBuffer:clear() self.position, self.limit = 0, #self.backing end
function ByteBuffer:flip() self.position, self.limit = 0, self.position end
function ByteBuffer:hasRemaining() return self.position < self.limit end

function ByteBuffer:take(count)
  local bytes = self.backing.bytes:sub(self.position + 1, math.min(self.position + count, self.limit))
  self.position = self.position + #bytes
  return bytes
end

-- Takes as much of `bytes` as fits and returns the rest.
function ByteBuffer:fill(bytes)
  local room = self.limit - self.position
  self:put(bytes:sub(1, room))
  return bytes:sub(room + 1)
end

-- Returns the Java classes by their full names, java.new for them, and java.luaify.
-- `next_nonce` gives the 12 random bytes for a frame.
function M.java_classes(next_nonce)
  local ByteBufferClass = {
    allocate = function(_, capacity)
      return new_buffer(M.java_bytes(('\0'):rep(capacity)))
    end,
    wrap = function(_, array)
      check_java_bytes(array, 'ByteBuffer.wrap')
      return new_buffer(array)
    end,
  }

  local Base64 = {
    DEFAULT = 0,
    NO_WRAP = 2,
    decode = function(_, text, flags)
      assert(type(text) == 'string' and math.type(flags) == 'integer', 'no matching method found: Base64.decode')
      return M.java_bytes(M.base64_decode(text) or error('java.lang.IllegalArgumentException: bad base-64', 0))
    end,
    encodeToString = function(_, array, flags)
      check_java_bytes(array, 'Base64.encodeToString')
      assert(flags == 2, 'without NO_WRAP Android breaks the text into lines')
      return M.base64_encode(array.bytes)
    end,
  }

  local MessageDigest = {
    getInstance = function(_, algorithm)
      assert(algorithm == 'SHA-256', 'java.security.NoSuchAlgorithmException')
      return {
        digest = function(_, array)
          check_java_bytes(array, 'MessageDigest.digest')
          return M.java_bytes(M.sha256(array.bytes))
        end,
      }
    end,
  }

  local SecureRandom, SecretKeySpec, GCMParameterSpec = {}, {}, {}
  local constructors = {
    [SecureRandom] = function()
      return {
        nextBytes = function(_, array)
          check_java_bytes(array, 'SecureRandom.nextBytes')
          assert(#array == 12, 'a nonce has 12 bytes')
          array.bytes = next_nonce()
        end,
      }
    end,
    [SecretKeySpec] = function(array, algorithm)
      check_java_bytes(array, 'SecretKeySpec.new')
      assert(algorithm == 'AES', 'java.security.InvalidKeyException')
      return { class = SecretKeySpec, key = array.bytes }
    end,
    [GCMParameterSpec] = function(tag_bits, array, offset, length)
      assert(tag_bits == 128, 'the tag must have all 128 bits')
      check_java_bytes(array, 'GCMParameterSpec.new')
      check_range(array, offset, length)
      return { class = GCMParameterSpec, nonce = array.bytes:sub(offset + 1, offset + length) }
    end,
  }

  local used_nonces = {}
  local Cipher = { ENCRYPT_MODE = 1, DECRYPT_MODE = 2 }
  function Cipher:getInstance(transformation)
    assert(transformation == 'AES/GCM/NoPadding', 'javax.crypto.NoSuchPaddingException')
    local cipher = {}
    local mode, key, nonce
    local aad = ''
    function cipher:init(new_mode, key_spec, parameters)
      assert(new_mode == 1 or new_mode == 2, 'no matching method found: Cipher.init')
      assert(key_spec.class == SecretKeySpec and parameters.class == GCMParameterSpec, 'no matching method found: Cipher.init')
      mode, key, nonce = new_mode, key_spec.key, parameters.nonce
      if mode == 1 then
        assert(not used_nonces[key .. nonce], 'a nonce must never encrypt twice')
        used_nonces[key .. nonce] = true
      end
    end
    function cipher:updateAAD(array, offset, length)
      assert(mode, 'java.lang.IllegalStateException: Cipher not initialized')
      check_java_bytes(array, 'Cipher.updateAAD')
      check_range(array, offset, length)
      aad = aad .. array.bytes:sub(offset + 1, offset + length)
    end
    function cipher:doFinal(array, offset, length)
      assert(mode, 'java.lang.IllegalStateException: Cipher not initialized')
      check_java_bytes(array, 'Cipher.doFinal')
      offset, length = offset or 0, length or #array
      check_range(array, offset, length)
      local input = array.bytes:sub(offset + 1, offset + length)
      if mode == 1 then
        return M.java_bytes(M.gcm_seal(key, nonce, aad, input))
      end
      return M.java_bytes(M.gcm_open(key, nonce, aad, input) or error('javax.crypto.AEADBadTagException', 0))
    end
    return cipher
  end

  local classes = {
    ['java.nio.ByteBuffer'] = ByteBufferClass,
    ['android.util.Base64'] = Base64,
    ['java.security.MessageDigest'] = MessageDigest,
    ['java.security.SecureRandom'] = SecureRandom,
    ['javax.crypto.Cipher'] = Cipher,
    ['javax.crypto.spec.GCMParameterSpec'] = GCMParameterSpec,
    ['javax.crypto.spec.SecretKeySpec'] = SecretKeySpec,
  }
  local function new(class, ...)
    local constructor = constructors[class] or error('unexpected java.new class', 2)
    return constructor(...)
  end
  local function luaify(buffer)
    assert(getmetatable(buffer) == ByteBuffer, 'java.luaify gives a string only for a ByteBuffer')
    return buffer.backing.bytes:sub(buffer.position + 1, buffer.limit)
  end
  return classes, new, luaify
end

return M
