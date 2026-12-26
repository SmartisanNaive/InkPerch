local M = {}

local function drawText(g, x, y, width, boxH, value, opts)
  g:text_box(x, y, width, boxH, value, opts)
end

local function measure(font, value, bold, tabular)
  if font and font.measure then
    return font:measure(value, { bold = bold, tabular = tabular })
  end
  return #tostring(value or '') * 10
end

local function pkgImage(ctx, key)
  if ctx.package and ctx.package.image then
    return ctx.package:image(key)
  end
  return nil
end

local function rule(g, x, y, width, ink)
  g:rect(x, y, width, 1, { fill = true, color = ink or 15 })
end

local function drawStatusIcon(g, cx, cy, s, ink, bg, kind)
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

local function drawEmptyIcon(g, cx, cy, kind)
  local s = 56
  local x0, y0 = cx - s // 2, cy - s // 2
  if kind == 'offline' or kind == 'error' then
    g:rect(x0, y0 + 6, s, s - 12, { radius = 10, line_width = 2, color = 15 })
    g:rect(cx - 2, y0 + 16, 4, 16, { fill = true, color = 15 })
    g:rect(cx - 2, y0 + 36, 4, 4, { fill = true, color = 15 })
  elseif kind == 'wait' then
    g:circle(cx, cy - 4, 22, { line_width = 2, color = 15 })
    g:circle(cx, cy - 4, 11, { line_width = 2, color = 15 })
    g:circle(cx, cy - 4, 4, { fill = true, color = 15 })
    g:rect(cx - 18, cy + 22, 36, 2, { fill = true, color = 15 })
  else
    local top, rim, bottom = cy - 18, cy, cy + 16
    g:polygon(
      { x0 + 8, top, x0 + s - 8, top, x0 + s, rim, x0 + s, bottom, x0, bottom, x0, rim },
      { line_width = 2, color = 15 }
    )
    g:polyline(
      { x0, rim, cx - 14, rim, cx - 9, rim + 7, cx + 9, rim + 7, cx + 14, rim, x0 + s, rim },
      { line_width = 2, color = 15 }
    )
    g:polyline({ cx - 8, top + 9, cx - 2, top + 15, cx + 9, top + 4 }, { line_width = 2, color = 15 })
  end
end

local function quotaBarText(q)
  if q.w and #q.w > 0 then
    local parts = {}
    for i = 1, math.min(2, #q.w) do
      local w = q.w[i]
      parts[#parts + 1] = w.l .. ' ' .. tostring(w.r) .. '%'
    end
    return table.concat(parts, ' · ')
  end
  return q.b or ''
end

function M.draw(ctx, g, vm)
  local w, h = ctx.screen.width, ctx.screen.height
  local M_PAD = 16
  local inner = w - M_PAD * 2
  local bodyFont = ctx.fonts.medium
  local noteFont = vm.note or bodyFont
  local titleFont = vm.title or ctx.fonts.large or bodyFont
  local bodyH = math.max(28, bodyFont.line_height or 24)
  local noteH = math.max(24, noteFont.line_height or 20)
  local titleH = math.max(32, titleFont.line_height or 28)
  local data, status, selected, detail, awake = vm.data, vm.status, vm.selected, vm.detail, vm.awake
  local quotas = data.quotas or {}
  local hasQuotas = #quotas > 0
  local quotaView = vm.quotaView == true

  g:clear(0)

  local offline = status == '已断开' or status == '蓝牙不可用'
  local bird = pkgImage(ctx, 'brand_bird')
  if offline then
    g:rect(M_PAD, 12, inner, 44, { radius = 8, fill = true, color = 15 })
    local textX = M_PAD + 14
    if bird then
      g:image(bird, textX, 21, { color = 0 })
      textX = textX + bird.width + 8
    end
    drawText(g, textX, 16, w // 2 - textX, 36, status, {
      font = bodyFont,
      color = 0,
      bold = true,
      valign = 'middle',
      wrap = 'none',
      overflow = 'ellipsis',
    })
    drawText(g, w // 2, 16, inner // 2 - 14, 36, '待处理 ' .. data.pending, {
      font = bodyFont,
      color = 0,
      bold = true,
      tabular = true,
      align = 'right',
      valign = 'middle',
      wrap = 'none',
      overflow = 'ellipsis',
    })
  else
    local brandX = M_PAD
    if bird then
      g:image(bird, brandX, 21, { color = 15 })
      brandX = brandX + bird.width + 6
    end
    local brandText = 'InkPerch'
    local brandW = measure(bodyFont, brandText, true, false)
    drawText(g, brandX, 16, brandW + 8, 36, brandText, {
      font = bodyFont,
      color = 15,
      bold = true,
      valign = 'middle',
      wrap = 'none',
    })

    local stW = measure(noteFont, status, false, false) + 20
    local stX = brandX + brandW + 12
    g:rect(stX, 20, stW, 28, { radius = 14, line_width = 1, color = 15 })
    drawText(g, stX, 20, stW, 28, status, {
      font = noteFont,
      color = 15,
      align = 'center',
      valign = 'middle',
      wrap = 'none',
    })

    local pendingText = '待处理 ' .. data.pending
    local pW = math.max(96, measure(noteFont, pendingText, true, true) + 22)
    local pX = w - M_PAD - pW
    if data.pending > 0 then
      g:rect(pX, 18, pW, 32, { radius = 8, fill = true, color = 15 })
      drawText(g, pX, 18, pW, 32, pendingText, {
        font = noteFont,
        color = 0,
        bold = true,
        tabular = true,
        align = 'center',
        valign = 'middle',
        wrap = 'none',
      })
    else
      g:rect(pX, 18, pW, 32, { radius = 8, line_width = 1, color = 15 })
      drawText(g, pX, 18, pW, 32, pendingText, {
        font = noteFont,
        color = 15,
        tabular = true,
        align = 'center',
        valign = 'middle',
        wrap = 'none',
      })
    end
  end

  local subY = 64
  if data.ok == false then
    g:rect(M_PAD, subY + 2, 8, 22, { radius = 2, fill = true, color = 15 })
    drawText(g, M_PAD + 16, subY, 220, 28, '数据源不可用', {
      font = noteFont,
      color = 15,
      bold = true,
      valign = 'middle',
      wrap = 'none',
      overflow = 'ellipsis',
    })
  else
    local subLabel = quotaView and ('Magpie 额度 · ' .. #quotas .. ' 项')
      or detail and '会话详情'
      or (#data.rows > 0 and ('会话列表 · ' .. #data.rows .. ' 项') or '会话看板')
    drawText(g, M_PAD, subY, 210, 28, subLabel, {
      font = noteFont,
      color = 15,
      tabular = true,
      valign = 'middle',
      wrap = 'none',
      overflow = 'ellipsis',
    })
  end
  rule(g, M_PAD, 96, inner, 15)

  if quotaView and hasQuotas then
    local qSize = vm.quotaPageSize or 4
    local qPage = vm.quotaPage or 1
    local startIdx = (qPage - 1) * qSize + 1
    local cardH, gap = 128, 10
    for i = startIdx, math.min(startIdx + qSize - 1, #quotas) do
      local q = quotas[i]
      local y = 108 + (i - startIdx) * (cardH + gap)
      g:rect(M_PAD, y, inner, cardH, { radius = 10, line_width = q.c and 2 or 1, color = 15 })
      local titleStr = q.n .. ((q.p and q.p ~= '') and (' · ' .. q.p) or '')
      drawText(g, M_PAD + 16, y + 10, inner - 130, bodyH, titleStr, {
        font = bodyFont,
        color = 15,
        bold = true,
        valign = 'middle',
        wrap = 'none',
        overflow = 'ellipsis',
      })
      if q.c then
        g:rect(w - M_PAD - 76, y + 12, 62, 26, { radius = 6, fill = true, color = 15 })
        drawText(g, w - M_PAD - 76, y + 12, 62, 26, '当前', {
          font = noteFont,
          color = 0,
          bold = true,
          align = 'center',
          valign = 'middle',
          wrap = 'none',
        })
      elseif q.b and q.b ~= '' then
        drawText(g, w - M_PAD - 120, y + 12, 104, 26, q.b, {
          font = bodyFont,
          color = 15,
          bold = true,
          tabular = true,
          align = 'right',
          valign = 'middle',
          wrap = 'none',
          overflow = 'ellipsis',
        })
      end
      local ws = q.w or {}
      if #ws > 0 then
        local colW = (inner - 44) // 2
        for wi = 1, math.min(2, #ws) do
          local win = ws[wi]
          local wx = M_PAD + 16 + (wi - 1) * (colW + 12)
          local wy = y + 50
          drawText(g, wx, wy, colW, noteH, win.l .. ' 剩 ' .. tostring(win.r) .. '%', {
            font = noteFont,
            color = 15,
            bold = win.r <= 10,
            tabular = true,
            valign = 'middle',
            wrap = 'none',
            overflow = 'ellipsis',
          })
          local barY = wy + 28
          g:rect(wx, barY, colW, 8, { radius = 4, line_width = 1, color = 15 })
          local fillW = math.floor(colW * win.r / 100)
          if fillW >= 4 then
            g:rect(wx, barY, fillW, 8, { radius = 4, fill = true, color = 15 })
          end
          if win.t and win.t ~= '' then
            drawText(g, wx, barY + 12, colW, noteH, '重置 ' .. win.t, {
              font = noteFont,
              color = 15,
              tabular = true,
              valign = 'middle',
              wrap = 'none',
              overflow = 'ellipsis',
            })
          end
        end
      elseif q.b and q.b ~= '' then
        drawText(g, M_PAD + 16, y + 60, inner - 32, bodyH, '余额 ' .. q.b, {
          font = bodyFont,
          color = 15,
          tabular = true,
          valign = 'middle',
          wrap = 'none',
          overflow = 'ellipsis',
        })
      end
    end
  end

  local r = selected >= 1 and data.rows[selected] or nil
  if not quotaView and hasQuotas and not (detail and r) then
    local q = quotas[1]
    local qY, qH = 104, 42
    local qSel = selected == 0
    g:rect(M_PAD, qY, inner, qH, { radius = 8, line_width = qSel and 3 or 1, color = 15 })
    if qSel then
      g:rect(M_PAD + 5, qY + 8, 4, qH - 16, { radius = 2, fill = true, color = 15 })
    end
    local qLeft = '额度 · ' .. q.n
    drawText(g, M_PAD + 16, qY, 178, qH, qLeft, {
      font = noteFont,
      color = 15,
      bold = true,
      valign = 'middle',
      wrap = 'none',
      overflow = 'ellipsis',
    })
    drawText(g, M_PAD + 196, qY, inner - 210, qH, quotaBarText(q) .. ' ›', {
      font = noteFont,
      color = 15,
      tabular = true,
      align = 'right',
      valign = 'middle',
      wrap = 'none',
      overflow = 'ellipsis',
    })
  end

  if quotaView and hasQuotas then
    -- Drawn above
  elseif detail and r then
    local pending = r.s == 'auth' or r.s == 'reply'
    local heroY, heroH = 112, 118
    if pending then
      g:rect(M_PAD, heroY, inner, heroH, { radius = 12, fill = true, color = 15 })
      g:rect(M_PAD + 4, heroY + 4, inner - 8, heroH - 8, { radius = 8, line_width = 2, color = 0 })
    else
      g:rect(M_PAD, heroY, inner, heroH, { radius = 12, line_width = 2, color = 15 })
    end
    local heroInk = pending and 0 or 15
    local heroBg = pending and 15 or 0
    drawStatusIcon(g, M_PAD + 34, heroY + 38, 26, heroInk, heroBg, r.s)
    drawText(g, M_PAD + 58, heroY + 20, inner - 76, titleH, vm.labels[r.s], {
      font = titleFont,
      color = heroInk,
      bold = true,
      valign = 'middle',
      wrap = 'none',
      overflow = 'ellipsis',
    })
    drawText(g, M_PAD + 24, heroY + 68, inner - 48, noteH, vm.hints[r.s] or '', {
      font = noteFont,
      color = heroInk,
      valign = 'middle',
      wrap = 'none',
      overflow = 'ellipsis',
    })

    local cardY, cardH = 246, 364
    g:rect(M_PAD, cardY, inner, cardH, { radius = 12, line_width = 1, color = 15 })
    drawText(g, M_PAD + 20, cardY + 12, inner - 40, noteH, '项目', {
      font = noteFont,
      color = 15,
      valign = 'middle',
      wrap = 'none',
    })
    g:text_box(M_PAD + 20, cardY + 38, inner - 40, titleH + 6, r.p, {
      font = titleFont,
      color = 15,
      bold = true,
      wrap = 'none',
      overflow = 'ellipsis',
    })

    local rowY = cardY + 90
    rule(g, M_PAD + 20, rowY, inner - 40, 15)
    drawText(g, M_PAD + 20, rowY + 10, 120, bodyH, '编号', {
      font = noteFont,
      color = 15,
      valign = 'middle',
      wrap = 'none',
    })
    drawText(g, M_PAD + 140, rowY + 10, inner - 160, bodyH, '#' .. r.i, {
      font = bodyFont,
      color = 15,
      bold = true,
      tabular = true,
      align = 'right',
      valign = 'middle',
      wrap = 'none',
      overflow = 'ellipsis',
    })

    rowY = rowY + 52
    rule(g, M_PAD + 20, rowY, inner - 40, 15)
    drawText(g, M_PAD + 20, rowY + 10, 120, bodyH, '分支', {
      font = noteFont,
      color = 15,
      valign = 'middle',
      wrap = 'none',
    })
    drawText(g, M_PAD + 140, rowY + 10, inner - 160, bodyH, (r.b and r.b ~= '') and r.b or '—', {
      font = bodyFont,
      color = 15,
      align = 'right',
      valign = 'middle',
      wrap = 'none',
      overflow = 'ellipsis',
    })

    rowY = rowY + 52
    rule(g, M_PAD + 20, rowY, inner - 40, 15)
    drawText(g, M_PAD + 20, rowY + 10, 120, bodyH, '更新时间', {
      font = noteFont,
      color = 15,
      valign = 'middle',
      wrap = 'none',
    })
    drawText(g, M_PAD + 140, rowY + 10, inner - 160, bodyH, r.t, {
      font = bodyFont,
      color = 15,
      tabular = true,
      align = 'right',
      valign = 'middle',
      wrap = 'none',
      overflow = 'ellipsis',
    })

    rowY = rowY + 52
    rule(g, M_PAD + 20, rowY, inner - 40, 15)
    drawText(g, M_PAD + 20, rowY + 10, inner - 40, noteH, '任务摘要', {
      font = noteFont,
      color = 15,
      valign = 'middle',
      wrap = 'none',
    })
    g:text_box(
      M_PAD + 20,
      rowY + 38,
      inner - 40,
      bodyH * 2 + 8,
      (r.m and r.m ~= '') and r.m or '暂无摘要',
      {
        font = bodyFont,
        color = 15,
        wrap = 'char',
        overflow = 'ellipsis',
      }
    )

    drawText(
      g,
      M_PAD,
      cardY + cardH + 22,
      inner,
      noteH,
      '↑↓ 切换会话  ·  OK / 返回 回到总览',
      {
        font = noteFont,
        color = 15,
        align = 'center',
        valign = 'middle',
        wrap = 'none',
      }
    )
  elseif #data.rows == 0 then
    local cy = hasQuotas and 356 or 336
    local headline, sub = '', ''
    local iconKind = 'empty'
    if data.ok == false then
      iconKind = 'error'
      headline = '数据源不可用'
      sub = '请检查 Mac 端 Magpie 是否正常运行'
    elseif data.ok == true then
      iconKind = 'empty'
      headline = '暂无会话'
      sub = '在 Magpie 中打开 Claude Code 开始任务'
    elseif offline then
      iconKind = 'offline'
      headline = status
      sub = status == '蓝牙不可用' and '请检查设备蓝牙状态'
        or '请在 Mac 面板重新连接此设备'
    else
      iconKind = 'wait'
      headline = status
      sub = status == '等待同步' and '蓝牙已连接，等待写入首份快照'
        or '请在 Mac 菜单栏点「扫描设备」连接'
    end
    local illustKey = (iconKind == 'wait' and 'illust_wait')
      or (iconKind == 'empty' and 'illust_empty')
      or ((iconKind == 'error' or iconKind == 'offline') and 'illust_error')
      or nil
    local illust = illustKey and pkgImage(ctx, illustKey) or nil
    if illust then
      local ix = math.max(0, (w - illust.width) // 2)
      local iy = math.max(112, cy - illust.height + 8)
      g:image(illust, ix, iy, { color = 15 })
      drawText(g, M_PAD + 16, iy + illust.height + 14, inner - 32, titleH, headline, {
        font = titleFont,
        color = 15,
        bold = true,
        align = 'center',
        valign = 'middle',
        wrap = 'none',
        overflow = 'ellipsis',
      })
      drawText(g, M_PAD + 16, iy + illust.height + 54, inner - 32, noteH, sub, {
        font = noteFont,
        color = 15,
        align = 'center',
        valign = 'middle',
        wrap = 'none',
        overflow = 'ellipsis',
      })
    else
      drawEmptyIcon(g, w // 2, cy - 36, iconKind)
      drawText(g, M_PAD + 16, cy + 12, inner - 32, titleH, headline, {
        font = titleFont,
        color = 15,
        bold = true,
        align = 'center',
        valign = 'middle',
        wrap = 'none',
        overflow = 'ellipsis',
      })
      drawText(g, M_PAD + 16, cy + 52, inner - 32, noteH, sub, {
        font = noteFont,
        color = 15,
        align = 'center',
        valign = 'middle',
        wrap = 'none',
        overflow = 'ellipsis',
      })
    end
  else
    local size = vm.pageSize
    local startIdx = (vm.page - 1) * size + 1
    local cardH, gap = 88, 10
    local listTop = hasQuotas and 156 or 108
    for i = startIdx, math.min(startIdx + size - 1, #data.rows) do
      local item = data.rows[i]
      local y = listTop + (i - startIdx) * (cardH + gap)
      local pending = item.s == 'auth' or item.s == 'reply'
      local isSel = i == selected
      local ink = pending and 0 or 15
      local bg = pending and 15 or 0

      if pending then
        g:rect(M_PAD, y, inner, cardH, { radius = 10, fill = true, color = 15 })
        if isSel then
          g:rect(M_PAD + 4, y + 4, inner - 8, cardH - 8, { radius = 7, line_width = 2, color = 0 })
        end
      else
        g:rect(M_PAD, y, inner, cardH, { radius = 10, line_width = isSel and 3 or 1, color = 15 })
        if isSel then
          g:rect(M_PAD + 6, y + 14, 5, cardH - 28, { radius = 2, fill = true, color = 15 })
        end
      end

      local leftX = M_PAD + 20
      drawStatusIcon(g, leftX + 10, y + 26, 20, ink, bg, item.s)

      local badgeW = vm.statusWidth
      local badgeX = w - M_PAD - badgeW - 14
      local titleX = leftX + 26
      local titleW = badgeX - titleX - 10
      drawText(g, titleX, y + 10, titleW, bodyH + 4, item.p ~= '' and item.p or '未命名项目', {
        font = bodyFont,
        color = ink,
        bold = true,
        valign = 'middle',
        wrap = 'none',
        overflow = 'ellipsis',
      })

      if pending then
        g:rect(badgeX, y + 12, badgeW, 28, { radius = 6, line_width = 1, color = 0 })
        drawText(g, badgeX, y + 12, badgeW, 28, vm.labels[item.s], {
          font = noteFont,
          color = 0,
          bold = true,
          align = 'center',
          valign = 'middle',
          wrap = 'none',
        })
      elseif item.s == 'fail' then
        g:rect(badgeX, y + 12, badgeW, 28, { radius = 6, fill = true, color = 15 })
        drawText(g, badgeX, y + 12, badgeW, 28, vm.labels[item.s], {
          font = noteFont,
          color = 0,
          bold = true,
          align = 'center',
          valign = 'middle',
          wrap = 'none',
        })
      else
        g:rect(badgeX, y + 12, badgeW, 28, { radius = 6, line_width = 1, color = 15 })
        drawText(g, badgeX, y + 12, badgeW, 28, vm.labels[item.s], {
          font = noteFont,
          color = 15,
          align = 'center',
          valign = 'middle',
          wrap = 'none',
        })
      end

      local partsMeta = { '#' .. item.i }
      if item.m and item.m ~= '' then
        partsMeta[#partsMeta + 1] = item.m
      end
      if item.b and item.b ~= '' then
        partsMeta[#partsMeta + 1] = item.b
      end
      local meta = table.concat(partsMeta, ' · ')
      drawText(g, titleX, y + 50, inner - 132, noteH, meta, {
        font = noteFont,
        color = ink,
        tabular = true,
        valign = 'middle',
        wrap = 'none',
        overflow = 'ellipsis',
      })
      drawText(g, w - M_PAD - 98, y + 50, 82, noteH, item.t, {
        font = noteFont,
        color = ink,
        tabular = true,
        align = 'right',
        valign = 'middle',
        wrap = 'none',
        overflow = 'ellipsis',
      })
    end
  end

  local footRuleY = h - 96
  rule(g, M_PAD, footRuleY, inner, 15)
  local syncStr = '上次同步 ' .. (data.at ~= '' and data.at or '--:--')
  drawText(g, M_PAD, h - 84, inner - 130, noteH + 4, syncStr, {
    font = noteFont,
    color = 15,
    tabular = true,
    valign = 'middle',
    wrap = 'none',
    overflow = 'ellipsis',
  })

  local rightFoot = quotaView
      and ((vm.quotaPage or 1) .. ' / ' .. math.max(1, math.ceil(#quotas / (vm.quotaPageSize or 4))) .. '  返回')
    or detail and '返回总览'
    or (vm.page .. ' / ' .. math.max(1, math.ceil(#data.rows / vm.pageSize)))
  drawText(g, w - M_PAD - 120, h - 84, 120, noteH + 4, rightFoot, {
    font = noteFont,
    color = 15,
    bold = true,
    tabular = true,
    align = 'right',
    valign = 'middle',
    wrap = 'none',
  })

  local awakeText = awake and '右键 · 桌面常驻 开（额外耗电）' or '右键 · 桌面常驻 关'
  drawText(g, M_PAD, h - 46, inner - 56, noteH + 8, awakeText, {
    font = noteFont,
    color = 15,
    valign = 'middle',
    wrap = 'none',
    overflow = 'ellipsis',
  })
  local swX, swY, swW, swH = w - M_PAD - 40, h - 41, 40, 20
  if awake then
    g:rect(swX, swY, swW, swH, { radius = 10, fill = true, color = 15 })
    g:circle(swX + swW - 10, swY + 10, 6, { fill = true, color = 0 })
  else
    g:rect(swX, swY, swW, swH, { radius = 10, line_width = 2, color = 15 })
    g:circle(swX + 10, swY + 10, 5, { fill = true, color = 15 })
  end
end

return M
