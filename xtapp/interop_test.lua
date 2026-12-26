-- Run by TestLuaInterop from this package, not bundled with the reader.
local receive = dofile('../../xtapp/app/domain/receiver.lua').new()
local expected =
  [[{"ok":true,"at":"14:32","rows":[{"i":"a1b2c3","p":"阅读器","s":"auth","t":"14:31","u":123,"b":"main","m":"修复蓝牙重连"}],"quotas":[{"n":"ChatGPT","p":"plus","c":true,"w":[{"l":"5h","r":18,"t":"19:50"},{"l":"7d","r":84,"t":"01-02 14:50"}]}]}]]
local ctx = {
  after = function()
    return { cancel = function() end }
  end,
  json = {
    decode = function(_, body)
      assert(body == expected, 'unexpected snapshot: ' .. body)
      return {
        ok = true,
        at = '14:32',
        rows = {
          {
            i = 'a1b2c3',
            p = '阅读器',
            s = 'auth',
            t = '14:31',
            u = 123,
            b = 'main',
            m = '修复蓝牙重连',
          },
        },
        quotas = {
          {
            n = 'ChatGPT',
            p = 'plus',
            c = true,
            w = {
              { l = '5h', r = 18, t = '19:50' },
              { l = '7d', r = 84, t = '01-02 14:50' },
            },
          },
        },
      }
    end,
  },
}
local result
while true do
  local prefix = io.read(2)
  if not prefix then
    break
  end
  assert(not result, 'snapshot published before final write')
  local size = string.unpack('>I2', prefix)
  local packet = assert(io.read(size))
  assert(#packet == size)
  result = receive(ctx, packet)
end
assert(result and result.pending == 1 and result.rows[1].p == '阅读器' and result.quotas[1].n == 'ChatGPT')
