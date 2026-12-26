local Receiver = require('domain.receiver')
local Board = require('ui.board')
local SERVICE = '3c2d6801-91ad-43ee-872d-17763301ab10'
local WRITE = '3c2d6802-91ad-43ee-872d-17763301ab10'
local labels = {
  run = '运行中',
  auth = '待授权',
  reply = '待回复',
  done = '本轮结束',
  fail = '失败',
  unknown = '未知',
}
local hints = {
  auth = '请回到 Mac 确认工具权限请求',
  reply = '请回到 Mac 回复当前会话提问',
  fail = '本轮任务执行失败，可在 Mac 查看详情',
  run = 'Claude Code 正在执行当前任务',
  done = '本轮任务已结束，等待下一步指令',
  unknown = '暂无实时 Hook 事件，可在 Mac 启用 Hooks',
}
local service, receive, lease, lastFrame
local statusWidth, note, title, firstDraw = 0, nil, nil, true

local function font_px(ctx, px)
  local font = ctx.fonts.size and ctx.fonts:size(px, '中')
  if font and font.px then
    return font
  end
  return px >= 28 and ctx.fonts.large or ctx.fonts.medium
end

local data = { rows = {}, quotas = {}, pending = 0, at = '' }
local status, selected, detail, quotaView, quotaPage, awake = '等待连接', 1, false, false, 1, false

local function hasQuotas()
  return data.quotas and #data.quotas > 0
end
local function pageSize(ctx)
  local base = hasQuotas() and 258 or 208
  return math.max(1, (ctx.screen.height - base) // 98)
end
local function page(ctx)
  if selected < 1 then
    return 1
  end
  return (selected - 1) // pageSize(ctx) + 1
end
local function quotaPageSize(ctx)
  return math.max(1, (ctx.screen.height - 216) // 138)
end

local function quotaSummary()
  if not hasQuotas() then
    return nil
  end
  local q = data.quotas[1]
  if q.w and #q.w > 0 then
    local parts = {}
    for i = 1, math.min(2, #q.w) do
      local w = q.w[i]
      local s = w.l .. ' ' .. tostring(w.r) .. '%'
      if i == 1 and w.t and w.t ~= '' then
        s = s .. ' (' .. w.t .. ')'
      end
      parts[#parts + 1] = s
    end
    return q.n .. ' · ' .. table.concat(parts, ' · ')
  end
  if q.b and q.b ~= '' then
    return q.n .. ' · ' .. q.b
  end
  return q.n
end

local function syncLockBoard(ctx)
  local items = {}
  for i = 1, math.min(4, #data.rows) do
    local r = data.rows[i]
    items[i] = { i = r.i, p = r.p, s = r.s, t = r.t, b = r.b, m = r.m }
  end
  ctx.state.lock_board = {
    status = status,
    ok = data.ok,
    at = data.at,
    pending = tonumber(data.pending) or 0,
    total = #data.rows,
    quota = quotaSummary(),
    items = items,
  }
  if ctx.save_state then
    ctx:save_state()
  end
end

local function publishWidget(ctx)
  if not ctx.widget or not ctx.widget.publish then
    return
  end
  local pend = tonumber(data.pending) or 0
  local total = #data.rows
  local offline = status == '已断开' or status == '蓝牙不可用'
  local at = (data.at and data.at ~= '') and data.at or '--:--'
  -- Indexed widget fields include text, numeric visibility flags and packaged images.
  ---@type table<string, string|integer|table>
  local snap = {
    pending = tostring(pend),
    pending_label = pend > 0 and '待处理任务' or (offline and '蓝牙已断开' or '无需处理'),
    summary = offline and '已断开'
      or (
        data.ok == false and '数据源不可用'
        or (total > 0 and (total .. ' 会话 · ' .. at) or '暂无会话')
      ),
    sync = offline and '已断开' or (at .. ' 同步'),
    summary_long = offline and ('已断开 · 上次同步 ' .. at)
      or (
        data.ok == false and '数据源不可用 · 请检查 Magpie'
        or ('上次同步 ' .. at .. ' · 共 ' .. total .. ' 个会话')
      ),
  }
  if pend > 0 then
    snap.has_pend = 1
    snap.badge_dark = '待处理 ' .. pend
  else
    snap.no_pend = 1
    snap.badge_light = offline and '已断开' or '无需处理'
  end
  local bird = ctx.package and ctx.package.image and ctx.package:image('brand_bird')
  if bird then
    snap.images = { bird = bird }
    snap.bird = 'bird'
  end
  for k = 0, 4 do
    local r = data.rows[k + 1]
    if r then
      local p = 'r' .. k
      snap[p] = (r.p and r.p ~= '') and r.p or '未命名项目'
      if r.s == 'auth' or r.s == 'reply' then
        snap[p .. '_pend'] = 1
      end
      snap[p .. '_st'] = labels[r.s] or '未知'
      local sub = r.m or r.b
      snap[p .. '_meta'] = '#'
        .. r.i
        .. (sub and (' · ' .. sub) or '')
        .. (r.t ~= '' and ('  ' .. r.t) or '')
    end
  end
  if total == 0 then
    snap.empty = data.ok == false and '数据源不可用'
      or (data.ok == true and '暂无活跃会话' or status)
  end
  local qs = quotaSummary()
  if qs then
    snap.quota = qs
  end
  local ok, err = ctx.widget:publish('board', snap)
  if not ok and ctx.log and ctx.log.warn then
    ctx.log:warn('widget publish failed: ' .. tostring(err))
  end
end

-- Only invalidate when something visible changes. InkApp controls the physical refresh area.
local function refresh(ctx)
  local parts = {
    status,
    data.pending,
    data.at,
    tostring(data.ok),
    tostring(awake),
    tostring(detail),
    tostring(quotaView),
    quotaPage,
    selected,
    #data.rows,
    #(data.quotas or {}),
  }
  local first = detail and selected or (page(ctx) - 1) * pageSize(ctx) + 1
  local last = detail and selected or first + pageSize(ctx) - 1
  for i = math.max(1, first), math.min(last, #data.rows) do
    local r = data.rows[i]
    parts[#parts + 1] = table.concat({ r.i, r.p, r.t, r.s, r.b or '', r.m or '' }, '\1')
  end
  for _, q in ipairs(data.quotas or {}) do
    local ws = {}
    for _, w in ipairs(q.w or {}) do
      ws[#ws + 1] = table.concat({ w.l, w.r, w.t or '' }, ':')
    end
    parts[#parts + 1] =
      table.concat({ q.n, q.p or '', q.b or '', tostring(q.c), table.concat(ws, ',') }, '\1')
  end
  local key = table.concat(parts, '\2')
  if lastFrame ~= key then
    lastFrame = key
    ctx:invalidate()
  end
end

local function reset(ctx)
  if receive then
    receive(ctx, nil)
  end
  receive = nil
end

local function onWrite(ctx, _, uuid, packet)
  if uuid ~= WRITE or not receive then
    return
  end
  local ok, nextData = pcall(receive, ctx, packet)
  if not ok or not nextData then
    return
  end
  local current = selected >= 1 and data.rows[selected] or nil
  local wasZero = selected == 0
  selected = #nextData.rows > 0 and 1 or 0
  if current and detail then
    detail = false
    for i, r in ipairs(nextData.rows) do
      if r.i == current.i then
        selected = i
        detail = true
        break
      end
    end
  elseif wasZero and nextData.quotas and #nextData.quotas > 0 and nextData.pending == 0 then
    selected = 0
  elseif current and nextData.pending <= data.pending then
    for i, r in ipairs(nextData.rows) do
      if r.i == current.i then
        selected = i
        break
      end
    end
  end
  if quotaView and (not nextData.quotas or #nextData.quotas == 0) then
    quotaView = false
  end
  data, status = nextData, '已连接'
  syncLockBoard(ctx)
  publishWidget(ctx)
  refresh(ctx)
end

local function renew(ctx)
  if not awake then
    return
  end
  ctx.device:keep_awake(120000)
  lease = ctx:after(90000, renew)
end

local function cancelLease(ctx)
  if lease then
    lease:cancel()
    lease = nil
    ctx.device:keep_awake(0)
  end
end

local function start(ctx, ble)
  if ctx.budget then
    ctx.budget:extend()
  end
  data = { rows = {}, quotas = {}, pending = 0, at = '' }
  status, selected, detail, quotaView, quotaPage, awake = '等待连接', 1, false, false, 1, false
  lastFrame, firstDraw = nil, true
  ctx:set_tick(0)
  note, title = font_px(ctx, 20), font_px(ctx, 28)
  statusWidth = 0
  for _, value in pairs(labels) do
    statusWidth = math.max(statusWidth, ctx.fonts.medium:measure(value, { bold = true }) + 20)
  end
  awake = ctx.state.inkperch_keep == true
  if awake then
    renew(ctx)
  end
  if not ble then
    status = '蓝牙不可用'
    syncLockBoard(ctx)
    publishWidget(ctx)
    refresh(ctx)
    return
  end
  service = ble:serve({ name = 'InkPerch', service = SERVICE, chars = { { uuid = WRITE, write = true } } }, {
    on_connect = function(c)
      reset(c)
      receive = Receiver.new()
      if data.at == '' then
        status = '等待同步'
      end
      refresh(c)
    end,
    on_write = onWrite,
    on_disconnect = function(c)
      reset(c)
      status = '已断开'
      syncLockBoard(c)
      publishWidget(c)
      refresh(c)
    end,
  })
  if not service then
    status = '蓝牙不可用'
  end
  syncLockBoard(ctx)
  publishWidget(ctx)
  refresh(ctx)
end

function on_load(ctx)
  start(ctx, ctx.ble)
end

function on_leave(ctx)
  cancelLease(ctx)
  reset(ctx)
  if service then
    service:close()
    service = nil
  end
end

function on_input(ctx, ev)
  if ev.type ~= 'key' then
    return false
  end
  if ev.key == 'back' then
    if not detail and not quotaView then
      return false
    end
    if ev.phase == 'up' then
      detail = false
      quotaView = false
      refresh(ctx)
    end
    return true
  end
  if ev.phase ~= 'down' then
    return false
  end
  if ev.key == 'right' then
    awake = not awake
    ctx.state.inkperch_keep = awake
    ctx:save_state()
    if awake then
      renew(ctx)
    else
      cancelLease(ctx)
    end
  elseif ev.key == 'left' and ctx.lockscreen then
    if ctx.lockscreen:is_default() then
      ctx.lockscreen:clear_default()
    else
      ctx.lockscreen:set_default()
    end
  elseif ev.key == 'ok' then
    if quotaView then
      quotaView = false
    elseif selected == 0 and hasQuotas() then
      quotaView = true
      quotaPage = 1
    elseif #data.rows > 0 and selected >= 1 then
      detail = not detail
    else
      return false
    end
  elseif ev.key == 'up' then
    if quotaView then
      quotaPage = math.max(1, quotaPage - 1)
    elseif detail and #data.rows > 0 then
      selected = math.max(1, selected - 1)
    elseif hasQuotas() or #data.rows > 0 then
      local minSel = hasQuotas() and 0 or 1
      selected = math.max(minSel, selected - 1)
    else
      return false
    end
  elseif ev.key == 'down' then
    if quotaView then
      local maxP = math.max(1, math.ceil(#(data.quotas or {}) / quotaPageSize(ctx)))
      quotaPage = math.min(maxP, quotaPage + 1)
    elseif #data.rows > 0 then
      selected = math.max(1, math.min(#data.rows, selected + 1))
    else
      return false
    end
  else
    return false
  end
  refresh(ctx)
  return true
end

function on_draw(ctx, g)
  if firstDraw and ctx.budget then
    firstDraw = false
    ctx.budget:extend()
  end
  Board.draw(ctx, g, {
    data = data,
    status = status,
    selected = selected,
    detail = detail,
    quotaView = quotaView,
    quotaPage = quotaPage,
    quotaPageSize = quotaPageSize(ctx),
    awake = awake,
    note = note,
    title = title,
    statusWidth = statusWidth,
    labels = labels,
    hints = hints,
    pageSize = pageSize(ctx),
    page = page(ctx),
  })
end
