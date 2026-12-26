local M = {}
local priority = { auth = 1, reply = 1, fail = 2, run = 3, done = 4, unknown = 4 }

local function text(v)
  return type(v) == 'string' and #v <= 256 and utf8.len(v) and not v:find('%c')
end

local function clock(v)
  return type(v) == 'string' and (v == '' or (v:match('^[0-2]%d:[0-5]%d$') and v < '24:00'))
end

local function validate(msg)
  if
    type(msg) ~= 'table'
    or type(msg.ok) ~= 'boolean'
    or not clock(msg.at)
    or msg.at == ''
    or type(msg.rows) ~= 'table'
  then
    return
  end
  local ids, count = {}, 0
  for i, r in pairs(msg.rows) do
    if
      type(i) ~= 'number'
      or type(r) ~= 'table'
      or not priority[r.s]
      or not text(r.i)
      or r.i == ''
      or ids[r.i]
      or not text(r.p)
      or not clock(r.t)
      or type(r.u) ~= 'number'
      or r.u % 1 ~= 0
      or (r.x ~= nil and not text(r.x))
    then
      return
    end
    ids[r.i] = true
    count = count + 1
  end
  if count > 100 or count ~= #msg.rows then
    return
  end
  msg.pending = 0
  for _, r in ipairs(msg.rows) do
    if priority[r.s] == 1 then
      msg.pending = msg.pending + 1
    end
  end
  table.sort(msg.rows, function(a, b)
    if priority[a.s] ~= priority[b.s] then
      return priority[a.s] < priority[b.s]
    end
    if a.u ~= b.u then
      return a.u > b.u
    end
    return a.i < b.i
  end)
  return msg
end

-- Compare big-endian bytes directly. The device's signed integers cannot hold uint32.
function M.new()
  local latest = string.rep('\0', 4)
  local parts, total, size, deadline
  return function(ctx, data)
    if not data then
      if deadline then
        deadline:cancel()
      end
      parts = nil
      return
    end
    if #data <= 8 or #data > 512 then
      return
    end
    local seq = data:sub(1, 4)
    local a, b, c, d = data:byte(5, 8)
    local index, n = a * 256 + b, c * 256 + d
    if seq < latest or n < 1 or n > 2048 or index >= n then
      return
    end
    if seq > latest then
      if deadline then
        deadline:cancel()
      end
      latest, parts = seq, nil
      if index ~= 0 then
        return
      end
      parts, total, size = {}, n, 0
      deadline = ctx:after(60000, function()
        if latest == seq then
          parts = nil
        end
      end)
      if not deadline then
        parts = nil
      end
    end
    if not parts then
      return
    end
    size = size + #data - 8
    if index ~= #parts or n ~= total or size > 16384 then
      parts = nil
      deadline:cancel()
      return
    end
    parts[index + 1] = data:sub(9)
    if #parts < total then
      return
    end
    deadline:cancel()
    if ctx.budget then
      ctx.budget:extend()
    end
    local body = table.concat(parts)
    parts = nil
    if utf8.len(body) then
      return validate(ctx.json:decode(body))
    end
  end
end

return M
