-- 在仓库根目录运行：lua xtapp/test.lua
package.path = 'xtapp/app/?.lua;' .. package.path
local handlers, closed, invalidated = {}, false, 0
---@type {ms:integer, cb:function, cancelled:boolean, cancel:function}?
local timer
local function lastTimer()
  return assert(timer, '应当已创建定时器')
end
local ops = {}
local service = {
  close = function()
    closed = true
  end,
}
local ctx = {
  state = {},
  fonts = { medium = {
    measure = function()
      return 120
    end,
  }, small = {} },
  screen = { width = 480, height = 800 },
  set_tick = function() end,
  save_state = function() end,
  after = function(_, ms, cb)
    timer = {
      ms = ms,
      cb = cb,
      cancelled = false,
      cancel = function(self)
        self.cancelled = true
      end,
    }
    return timer
  end,
  invalidate = function()
    invalidated = invalidated + 1
  end,
  device = { keep_awake = function() end },
  ble = {
    serve = function(_, o, h)
      assert(o.name == 'InkPerch')
      handlers = h
      return service
    end,
  },
  json = {
    decode = function(_, body)
      if body == 'bad' then
        return nil, 'invalid_argument'
      end
      if body == 'empty' then
        return { ok = true, at = '10:02', rows = {} }
      end
      if body == 'offline' then
        return { ok = false, at = '10:02', rows = {} }
      end
      if body == 'quota' then
        return {
          ok = true,
          at = '10:05',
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
            { n = 'Jiji API', b = '$12.34' },
          },
          rows = {
            { i = 'a', p = '项目', s = 'done', t = '10:00', u = 1, b = 'main', m = '补全单元测试' },
          },
        }
      end
      assert(body == '项目')
      return {
        ok = true,
        at = '10:02',
        rows = {
          { i = 'a', p = '项目', s = 'done', t = '10:00', u = 1 },
          { i = 'b', p = '项目', s = 'reply', t = '10:01', u = 2 },
          { i = 'c', p = '项目', s = 'auth', t = '10:01', u = 3 },
          { i = 'd', p = '项目', s = 'fail', t = '10:01', u = 4 },
          { i = 'e', p = '项目', s = 'run', t = '10:01', u = 5 },
          { i = 'f', p = '项目', s = 'unknown', t = '10:01', u = 6 },
          { i = 'g', p = '项目', s = 'done', t = '10:01', u = 7 },
        },
      }
    end,
  },
}
local function record(_, x, y, w, h, value, opts)
  assert(x >= 0 and y >= 0 and x + w <= 480 and y + h <= 800)
  if type(value) == 'string' then
    ops[#ops + 1] = { value, opts.color }
  end
end
local noop = function() end
local imagesDrawn = 0
local widgetPublished = nil
local screen = {
  clear = function()
    ops = {}
  end,
  rect = record,
  circle = noop,
  polyline = noop,
  polygon = noop,
  text_box = record,
  image = function(_, img, x, y)
    assert(img and x >= 0 and y >= 0)
    imagesDrawn = imagesDrawn + 1
  end,
}
local function check(value, ink)
  on_draw(ctx, screen)
  for _, op in ipairs(ops) do
    if op[1] == value and (not ink or op[2] == ink) then
      return
    end
  end
  error('missing ' .. value)
end
local function write(seq, index, total, value)
  handlers.on_write(
    ctx,
    service,
    '3c2d6802-91ad-43ee-872d-17763301ab10',
    string.pack('>I4I2I2', seq, index, total) .. value
  )
end
local function key(k, phase)
  return on_input(ctx, { type = 'key', key = k, phase = phase or 'down' })
end
require('index')
on_load(ctx)
check('等待连接')
handlers.on_connect(ctx)
check('等待同步')
local before = invalidated
write(1, 0, 2, '项')
write(2, 0, 3, '项')
write(2, 2, 3, '目')
write(3, 0, 1, 'bad')
write(4, 0, 2049, '项')
write(5, 0, 2, ('项目'):sub(1, 1))
assert(invalidated == before)
write(5, 1, 2, ('项目'):sub(2))
assert(lastTimer().cancelled)
check('待回复', 0)
check('待授权', 0)
local saved = invalidated
write(4, 0, 1, 'empty')
write(5, 0, 1, 'empty')
assert(saved == invalidated)
assert(key('ok'))
check('#c')
assert(key('back', 'up'))
check('待处理 2')
for i = 1, 6 do
  assert(key('down'))
end
check('2 / 2')
check('#a')
assert(key('up'))
check('1 / 2')
assert(key('back') == false)
write(6, 0, 1, 'empty')
check('暂无会话')
write(7, 0, 1, 'offline')
check('数据源不可用')
key('right')
check('右键 · 桌面常驻 开（额外耗电）')
local first = timer
lastTimer().cb(ctx)
assert(first ~= timer)
key('right')
assert(lastTimer().cancelled)
handlers.on_disconnect(ctx)
check('已断开')
handlers.on_connect(ctx)
write(1, 0, 2, 'em')
check('已断开')
write(1, 1, 2, 'pty')
check('暂无会话')
check('已连接')
write(2, 0, 2, '项')
assert(lastTimer().ms == 60000)
lastTimer().cb(ctx)
write(2, 1, 2, '目')
check('暂无会话')
write(3, 0, 1, '项目')
check('待处理 2')
key('right')
assert(lastTimer().ms == 90000 and not lastTimer().cancelled)
on_leave(ctx)
assert(closed and lastTimer().cancelled)
ctx.package = {
  image = function(_, k)
    if k == 'brand_bird' then
      return { width = 26, height = 26 }
    end
    if k == 'illust_empty' then
      return { width = 220, height = 152 }
    end
    if k == 'illust_error' then
      return { width = 200, height = 160 }
    end
    if k == 'illust_wait' then
      return { width = 192, height = 164 }
    end
  end,
}
ctx.widget = {
  publish = function(_, id, snap)
    assert(id == 'board')
    widgetPublished = snap
  end,
}
on_load(ctx)
check('等待连接')
check('待处理 0')
handlers.on_connect(ctx)
check('等待同步')
write(1, 0, 1, 'empty')
on_draw(ctx, screen)
assert(imagesDrawn >= 2)
assert(ctx.state.lock_board and ctx.state.lock_board.ok == true)
assert(widgetPublished and widgetPublished.empty == '暂无活跃会话')
write(2, 0, 1, 'offline')
on_draw(ctx, screen)
assert(ctx.state.lock_board.ok == false)
assert(widgetPublished and widgetPublished.empty == '数据源不可用')
write(3, 0, 1, '项目')
assert(ctx.state.lock_board.pending == 2 and #ctx.state.lock_board.items == 4)
assert(
  widgetPublished
    and widgetPublished.pending == '2'
    and widgetPublished.has_pend == 1
    and widgetPublished.r0_pend == 1
)
assert(key('ok'))
assert(key('back', 'up'))

-- Verify Magpie quota bar, quota detail view, lockscreen strip, and widget field
write(4, 0, 1, 'quota')
check('额度 · ChatGPT')
assert(ctx.state.lock_board.quota == 'ChatGPT · 5h 18% (19:50) · 7d 84%')
assert(widgetPublished and widgetPublished.quota == 'ChatGPT · 5h 18% (19:50) · 7d 84%')
assert(key('up'))
assert(key('ok'))
check('Magpie 额度 · 2 项')
check('Jiji API')
assert(key('back', 'up'))
check('额度 · ChatGPT')
on_leave(ctx)

-- Verify lockscreen.lua rendering with synced lock_board (including quota strip)
ctx.clock = {
  now = function()
    return { valid = true, month = 12, day = 26, weekday = 6, hour = 9, minute = 41 }
  end,
}
dofile('xtapp/app/lockscreen.lua')
on_load(ctx)
ops = {}
on_draw(ctx, screen)
local hasTime, hasQuota = false, false
for _, op in ipairs(ops) do
  if op[1] == '09:41' then
    hasTime = true
  end
  if op[1] == '额度 · ChatGPT · 5h 18% (19:50) · 7d 84%' then
    hasQuota = true
  end
end
assert(hasTime and hasQuota)
package.loaded['index'] = nil
require('index')

-- Exercise the generated Studio entry, including the separate mock transport.
if arg[1] then
  package.loaded['domain.receiver'] = nil
  package.loaded['ui.board'] = nil
  -- Don't fall back to production modules if the generated package is incomplete.
  package.path = arg[1] .. '/?.lua;' .. arg[1] .. '/?/init.lua'
  ctx.ble = nil
  local decoded = ctx.json.decode
  ctx.json.decode = function(self, body)
    assert(body:match('^%{') and body:match('%}$') and utf8.len(body))
    if body:find('"ok":false', 1, true) then
      return decoded(self, 'offline')
    end
    if body:find('"rows":[]', 1, true) then
      return decoded(self, 'empty')
    end
    assert(body:find('文档索引', 1, true))
    return decoded(self, '项目')
  end
  dofile(arg[1] .. '/index.lua')
  on_load(ctx)
  check('待处理 2')
  check('模拟 · 左键切换')
  key('left')
  check('已断开')
  check('待处理 2')
  key('left')
  check('数据源不可用')
  key('left')
  check('暂无会话')
  key('left')
  check('已连接')
  check('待处理 2')
  on_leave(ctx)
end
print('InkPerch XTAPP: 分片、排序、详情、断连和生命周期测试通过')
