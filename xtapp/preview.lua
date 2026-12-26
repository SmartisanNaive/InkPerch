-- Installed only in the Studio build. No hardware or local session data.
return function(start, getNote)
  local mock = {}
  ---@type {on_connect: function, on_disconnect: function, on_write: function}?
  local handlers
  local characteristic, scene = '', 1
  local service = {
    close = function()
      handlers = nil
    end,
  }
  function mock:serve(options, callbacks)
    handlers, characteristic = callbacks, options.chars[1].uuid
    return service
  end

  local sample = [[{"ok":true,"at":"14:32","quotas":[
 {"n":"ChatGPT","p":"plus","c":true,"w":[{"l":"5h","r":18,"t":"19:50"},{"l":"7d","r":84,"t":"01-02 14:50"}]},
 {"n":"Jiji API","b":"$12.34"}
],"rows":[
 {"i":"761b09","p":"笔记整理","s":"done","t":"14:20","u":20,"b":"main","m":"整理本周读书笔记"},
 {"i":"3bc205","p":"阅读器","s":"run","t":"14:30","u":30,"b":"feat/search","m":"优化全文索引速度"},
 {"i":"3a2e61","p":"阅读器","s":"auth","t":"14:32","u":32,"b":"fix/ble","m":"修复蓝牙重连超时"},
 {"i":"174a22","p":"日历同步","s":"fail","t":"14:29","u":29,"b":"main","m":"触发限流"},
 {"i":"94df06","p":"相册","s":"reply","t":"14:31","u":31,"b":"feat/import","m":"选择导出的相册格式"},
 {"i":"ec7c81","p":"主题编辑器","s":"run","t":"14:27","u":27,"b":"main","m":"调整对比度配色"},
 {"i":"229c31","p":"文档索引","s":"unknown","t":"14:18","u":18,"b":"docs"}
]}]]
  local function simulate(ctx)
    local events = assert(handlers, '模拟蓝牙服务未启动')
    if scene == 2 then
      events.on_disconnect(ctx, service)
      return
    end
    if scene == 1 or scene == 3 then
      events.on_connect(ctx, service, {})
    end
    local body = scene == 3 and '{"ok":false,"at":"14:35","rows":[]}'
      or scene == 4 and '{"ok":true,"at":"14:36","rows":[]}'
      or sample
    local total = math.ceil(#body / 64)
    for i = 0, total - 1 do
      local header = string.char(0, 0, 0, scene == 4 and 2 or 1, 0, i, 0, total)
      events.on_write(ctx, service, characteristic, header .. body:sub(i * 64 + 1, i * 64 + 64))
    end
  end
  local input, draw = on_input, on_draw
  function on_load(ctx)
    start(ctx, mock)
    simulate(ctx)
  end
  function on_input(ctx, ev)
    if ev.type == 'key' and ev.key == 'left' then
      if ev.phase == 'down' then
        scene = scene % 4 + 1
        if scene == 1 then
          assert(handlers).on_disconnect(ctx, service)
        end
        simulate(ctx)
      end
      return true
    end
    return input(ctx, ev)
  end
  function on_draw(ctx, g)
    draw(ctx, g)
    local w = ctx.screen.width
    g:text_box(w - 246, 64, 230, 28, '模拟 · 左键切换', {
      font = getNote(),
      align = 'right',
      valign = 'middle',
      color = 15,
      wrap = 'none',
      overflow = 'ellipsis',
    })
  end
end
