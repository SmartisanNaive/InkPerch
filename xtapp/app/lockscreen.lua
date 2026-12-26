local WEEKDAYS = { '日', '一', '二', '三', '四', '五', '六' }
local LABELS = {
  run = '运行中',
  auth = '待授权',
  reply = '待回复',
  done = '本轮结束',
  fail = '失败',
  unknown = '未知',
}
local clockFont, titleFont, noteFont
local badgeWidth = 0

local function font_px(ctx, px, sample)
  local font = ctx.fonts.size and ctx.fonts:size(px, sample or '中')
  if font and font.px then
    return font
  end
  return px >= 28 and ctx.fonts.large or ctx.fonts.medium
end

function on_load(ctx)
  clockFont = font_px(ctx, 56, '0123456789:')
  titleFont = font_px(ctx, 28)
  noteFont = font_px(ctx, 20)
  badgeWidth = 0
  for _, v in pairs(LABELS) do
    badgeWidth = math.max(badgeWidth, ctx.fonts.medium:measure(v, { bold = true }) + 20)
  end
end

function on_draw(ctx, g)
  local w, h = ctx.screen.width, ctx.screen.height
  local M = 20
  local inner = w - M * 2
  local bodyFont = ctx.fonts.medium
  local nFont = noteFont or bodyFont
  local tFont = titleFont or ctx.fonts.large or bodyFont
  local cFont = clockFont or tFont
  local bodyH = math.max(28, bodyFont.line_height or 24)
  local noteH = math.max(24, nFont.line_height or 20)
  local titleH = math.max(32, tFont.line_height or 28)
  local clockH = math.max(56, cFont.line_height or 56)

  local function pkgImage(key)
    if ctx.package and ctx.package.image then
      return ctx.package:image(key)
    end
    return nil
  end

  local function drawStatusIcon(cx, cy, s, ink, bg, kind)
    local r = math.max(6, s // 2)
    if kind == 'auth' or kind == 'reply' then
      g:circle(cx, cy, r, { fill = true, color = ink })
      if kind == 'auth' then
        g:rect(cx - 1, cy - 5, 3, 6, { fill = true, color = bg })
        g:rect(cx - 1, cy + 3, 3, 3, { fill = true, color = bg })
      else
        g:rect(cx - 5, cy - 1, 2, 3, { fill = true, color = bg })
        g:rect(cx - 1, cy - 1, 2, 3, { fill = true, color = bg })
        g:rect(cx + 3, cy - 1, 2, 3, { fill = true, color = bg })
      end
    elseif kind == 'fail' then
      g:rect(cx - r, cy - r, r * 2, r * 2, { radius = 4, line_width = 2, color = ink })
      g:rect(cx - 1, cy - 4, 2, 5, { fill = true, color = ink })
      g:rect(cx - 1, cy + 3, 2, 2, { fill = true, color = ink })
    elseif kind == 'run' then
      g:circle(cx, cy, r, { line_width = 2, color = ink })
      g:circle(cx, cy, math.max(3, r // 2), { fill = true, color = ink })
    elseif kind == 'done' then
      g:circle(cx, cy, r, { line_width = 2, color = ink })
      g:polyline({ cx - 4, cy, cx - 1, cy + 3, cx + 4, cy - 3 }, { line_width = 2, color = ink })
    else
      g:circle(cx, cy, r - 1, { line_width = 2, color = ink })
    end
  end

  g:clear(0)

  local board = ctx.state.lock_board or {}
  local status = board.status or '等待同步'
  local offline = status == '已断开' or status == '蓝牙不可用'
  local at = (board.at and board.at ~= '') and board.at or '--:--'
  local bird = pkgImage('brand_bird')

  -- Top lockscreen bar
  local brandX = M
  if bird then
    g:image(bird, brandX, 20, { color = 15 })
    brandX = brandX + bird.width + 8
  end
  g:text_box(
    brandX,
    16,
    200,
    34,
    'InkPerch 锁屏',
    { font = bodyFont, color = 15, bold = true, valign = 'middle', wrap = 'none' }
  )
  local rightLabel = offline and '已断开' or ('同步 ' .. at)
  if offline then
    g:rect(w - M - 92, 18, 92, 30, { radius = 15, fill = true, color = 15 })
    g:text_box(
      w - M - 92,
      18,
      92,
      30,
      rightLabel,
      { font = nFont, color = 0, bold = true, align = 'center', valign = 'middle', wrap = 'none' }
    )
  else
    g:rect(w - M - 122, 18, 122, 30, { radius = 15, line_width = 1, color = 15 })
    g:text_box(
      w - M - 122,
      18,
      122,
      30,
      rightLabel,
      { font = nFont, color = 15, tabular = true, align = 'center', valign = 'middle', wrap = 'none' }
    )
  end
  g:rect(M, 60, inner, 1, { fill = true, color = 15 })

  -- Clock section
  local now = ctx.clock:now()
  if now and now.valid and now.hour ~= nil and now.minute ~= nil then
    local timeStr = string.format('%02d:%02d', now.hour, now.minute)
    local dateStr =
      string.format('%02d月%02d日 · 周%s', now.month, now.day, WEEKDAYS[(now.weekday or 0) + 1] or '')
    g:text_box(M, 76, inner, clockH + 4, timeStr, {
      font = cFont,
      color = 15,
      bold = true,
      tabular = true,
      align = 'center',
      valign = 'middle',
      wrap = 'none',
    })
    g:text_box(
      M,
      76 + clockH + 8,
      inner,
      noteH + 4,
      dateStr,
      { font = nFont, color = 15, tabular = true, align = 'center', valign = 'middle', wrap = 'none' }
    )
  else
    g:text_box(
      M,
      98,
      inner,
      titleH + 8,
      '时间未校准',
      { font = tFont, color = 15, bold = true, align = 'center', valign = 'middle', wrap = 'none' }
    )
  end

  -- Summary banner
  local sumY, sumH = 192, 58
  local pending = tonumber(board.pending) or 0
  local total = tonumber(board.total) or 0
  if pending > 0 then
    g:rect(M, sumY, inner, sumH, { radius = 10, fill = true, color = 15 })
    g:rect(M + 4, sumY + 4, inner - 8, sumH - 8, { radius = 7, line_width = 2, color = 0 })
    g:text_box(
      M + 16,
      sumY,
      inner - 32,
      sumH,
      string.format('待处理 %d 项 · 请回到 Mac 确认', pending),
      {
        font = bodyFont,
        color = 0,
        bold = true,
        tabular = true,
        align = 'center',
        valign = 'middle',
        wrap = 'none',
        overflow = 'ellipsis',
      }
    )
  elseif board.ok == false then
    g:rect(M, sumY, inner, sumH, { radius = 10, line_width = 2, color = 15 })
    g:text_box(M + 16, sumY, inner - 32, sumH, '数据源不可用 · 请检查 Magpie', {
      font = bodyFont,
      color = 15,
      bold = true,
      align = 'center',
      valign = 'middle',
      wrap = 'none',
      overflow = 'ellipsis',
    })
  elseif total > 0 then
    g:rect(M, sumY, inner, sumH, { radius = 10, line_width = 2, color = 15 })
    g:text_box(
      M + 16,
      sumY,
      inner - 32,
      sumH,
      string.format('共 %d 个会话 · 当前无需处理', total),
      {
        font = bodyFont,
        color = 15,
        bold = true,
        tabular = true,
        align = 'center',
        valign = 'middle',
        wrap = 'none',
        overflow = 'ellipsis',
      }
    )
  else
    g:rect(M, sumY, inner, sumH, { radius = 10, line_width = 1, color = 15 })
    g:text_box(
      M + 16,
      sumY,
      inner - 32,
      sumH,
      board.ok == true and '暂无活跃会话' or '等待主机写入首份快照',
      {
        font = bodyFont,
        color = 15,
        align = 'center',
        valign = 'middle',
        wrap = 'none',
        overflow = 'ellipsis',
      }
    )
  end

  -- Optional Magpie quota strip
  local quotaStr = (type(board.quota) == 'string' and board.quota ~= '') and board.quota or nil
  local listY = 272
  if quotaStr then
    local qY, qH = sumY + sumH + 10, 34
    g:rect(M, qY, inner, qH, { radius = 8, line_width = 1, color = 15 })
    g:text_box(M + 12, qY, inner - 24, qH, '额度 · ' .. quotaStr, {
      font = nFont,
      color = 15,
      tabular = true,
      align = 'center',
      valign = 'middle',
      wrap = 'none',
      overflow = 'ellipsis',
    })
    listY = qY + qH + 12
  end

  -- Top sessions (max 4 on lockscreen, or 3 when quota strip is shown)
  local items = type(board.items) == 'table' and board.items or {}
  if #items > 0 then
    local cardH = 88
    local gap = 12
    local limit = math.min(quotaStr and 3 or 4, #items)
    for idx = 1, limit do
      local item = items[idx]
      local y = listY + (idx - 1) * (cardH + gap)
      local isPend = item.s == 'auth' or item.s == 'reply'
      local ink = isPend and 0 or 15
      local bg = isPend and 15 or 0
      if isPend then
        g:rect(M, y, inner, cardH, { radius = 10, fill = true, color = 15 })
      else
        g:rect(M, y, inner, cardH, { radius = 10, line_width = 1, color = 15 })
      end
      drawStatusIcon(M + 26, y + 26, 20, ink, bg, item.s)
      local bW = badgeWidth
      local bX = w - M - bW - 14
      local tX = M + 44
      local tW = bX - tX - 10
      g:text_box(
        tX,
        y + 10,
        tW,
        bodyH + 4,
        (item.p and item.p ~= '') and item.p or '未命名项目',
        { font = bodyFont, color = ink, bold = true, valign = 'middle', wrap = 'none', overflow = 'ellipsis' }
      )
      g:rect(bX, y + 12, bW, 28, { radius = 6, line_width = 1, color = isPend and 0 or 15 })
      g:text_box(
        bX,
        y + 12,
        bW,
        28,
        LABELS[item.s] or '未知',
        { font = nFont, color = ink, bold = isPend, align = 'center', valign = 'middle', wrap = 'none' }
      )
      local sub = item.m or item.b
      local meta = '#' .. tostring(item.i or '') .. (sub and (' · ' .. sub) or '')
      g:text_box(
        tX,
        y + 50,
        inner - 140,
        noteH,
        meta,
        { font = nFont, color = ink, tabular = true, valign = 'middle', wrap = 'none', overflow = 'ellipsis' }
      )
      g:text_box(w - M - 98, y + 50, 82, noteH, item.t or '', {
        font = nFont,
        color = ink,
        tabular = true,
        align = 'right',
        valign = 'middle',
        wrap = 'none',
        overflow = 'ellipsis',
      })
    end
    if total > limit then
      g:text_box(
        M,
        listY + limit * (cardH + gap) + 4,
        inner,
        noteH + 4,
        string.format('另有 %d 个会话，解锁后查看全部', total - limit),
        { font = nFont, color = 15, align = 'center', valign = 'middle', wrap = 'none' }
      )
    end
  else
    local key = (board.ok == false or offline) and 'illust_error'
      or (board.ok == true and 'illust_empty' or 'illust_wait')
    local illust = pkgImage(key)
    if illust then
      local ix = math.max(0, (w - illust.width) // 2)
      local iy = 340
      g:image(illust, ix, iy, { color = 15 })
      local cap = board.ok == false and '请检查 Mac 端 Magpie 数据源'
        or (board.ok == true and '保持专注，一切井井有条' or '请打开 InkPerch 连接同步')
      g:text_box(
        M,
        iy + illust.height + 20,
        inner,
        bodyH + 4,
        cap,
        { font = bodyFont, color = 15, align = 'center', valign = 'middle', wrap = 'none' }
      )
    end
  end

  -- Bottom lockscreen note
  g:rect(M, h - 56, inner, 1, { fill = true, color = 15 })
  g:text_box(
    M,
    h - 46,
    inner,
    noteH + 6,
    '按电源键解锁 · 休眠期间暂停蓝牙同步',
    { font = nFont, color = 15, align = 'center', valign = 'middle', wrap = 'none', overflow = 'ellipsis' }
  )
end
