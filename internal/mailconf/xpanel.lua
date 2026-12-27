-- SPDX-License-Identifier: Apache-2.0
-- Managed by xPanel. Changes are overwritten; the values are in mail.json.
local ucl = require "ucl"
local util = require "rspamd_util"
local logger = require "rspamd_logger"
local redis = require "lua_redis"

local f = io.open("@CONF@", "r")
if not f then return end
local parser = ucl.parser()
local ok = parser:parse_string(f:read("*a"))
f:close()
if not ok then return end
local conf = parser:get_object()

local blocked = {}
for _, c in ipairs(conf.countries or {}) do blocked[c] = true end
local here = {}
for _, a in ipairs(conf.own_ips or {}) do here[a] = true end
local trusted = {}
do
  local rspamd_ip = require "rspamd_ip"
  for _, n in ipairs(conf.trusted or {}) do
    local net, bits = n:match("^([^/]+)/?(%d*)$")
    local ip = rspamd_ip.from_string(net)
    if ip and ip:is_valid() then
      bits = tonumber(bits) or (ip:get_version() == 6 and 128 or 32)
      trusted[#trusted + 1] = { ip:apply_mask(bits), bits }
    end
  end
end

-- own mail: from a login or from a program on this server
local function own(task)
  if task:get_user() then return true end
  local ip = task:get_from_ip()
  if not ip or not ip:is_valid() then return true end
  local s = ip:to_string()
  return s:sub(1, 4) == "127." or s == "::1" or here[s] == true
end

local function is_trusted(task)
  local ip = task:get_from_ip()
  if not ip or not ip:is_valid() then return false end
  for _, t in ipairs(trusted) do
    if ip:get_version() == t[1]:get_version() and ip:apply_mask(t[2]) == t[1] then return true end
  end
  return false
end

local function sender_domain(task)
  local user = task:get_user()
  local d = user and user:match("@([^@]+)$")
  if not d then
    local from = task:get_from("smtp")
    d = from and from[1] and from[1].domain
  end
  if not d or d == "" then
    local from = task:get_from("mime")
    d = from and from[1] and from[1].domain
  end
  return d and d ~= "" and d:lower() or nil
end

-- accounts whose outgoing mail is stopped or waits
local stop, hold = conf.stop or {}, conf.hold or {}
if next(stop) ~= nil or next(hold) ~= nil then
  rspamd_config:register_symbol({
    name = "XPANEL_SENDER", type = "prefilter", priority = 6,
    callback = function(task)
      if not own(task) then return end
      local from = task:get_from("smtp")
      local addr = from and from[1] and from[1].addr and from[1].addr:lower() or ""
      local names = { sender_domain(task) or "", addr, addr:match("@([^@]+)$") or "" }
      for _, n in ipairs(names) do
        if stop[n] then
          task:set_pre_result("reject", "This account may not send mail", "xpanel")
          return
        end
      end
      for _, n in ipairs(names) do
        if hold[n] then
          task:set_pre_result("quarantine", "Outgoing mail of this account is on hold", "xpanel")
          return
        end
      end
    end,
  })
end

-- mail per hour and domain; a recipient counts as one message. What is over
-- the limit is remembered by message, so trying again does not count again.
-- returns 0 = send, 1 = later, 2 = refuse
local db = redis.parse_redis_server("xpanel") or redis.parse_redis_server("ratelimit")
local count = [[
local sent, add = tonumber(redis.call('GET', KEYS[1]) or '0'), tonumber(ARGV[1])
if sent + add <= tonumber(ARGV[2]) then
  redis.call('INCRBY', KEYS[1], add)
  redis.call('EXPIRE', KEYS[1], 7200)
  return 0
end
if redis.call('HEXISTS', KEYS[2], ARGV[4]) == 1 then return 1 end
local over = 0
for _, v in ipairs(redis.call('HVALS', KEYS[2])) do over = over + tonumber(v) end
if tonumber(ARGV[2]) + over + add > tonumber(ARGV[3]) then return 2 end
redis.call('HSET', KEYS[2], ARGV[4], add)
redis.call('EXPIRE', KEYS[2], 7200)
return 1]]
local limited = (conf.hourly or 0) > 0 or next(conf.domains or {}) ~= nil
if db and limited then
  rspamd_config:register_symbol({
    name = "XPANEL_HOURLY", type = "prefilter", priority = 5,
    callback = function(task)
      if not own(task) then return end
      local domain = sender_domain(task)
      if not domain then return end
      local limit = (conf.domains or {})[domain] or conf.hourly or 0
      local rcpts = task:get_recipients("smtp") or {}
      if limit <= 0 or #rcpts == 0 then return end
      local key = "xpanel:out:" .. domain .. ":" .. os.date("!%Y%m%d%H")
      redis.redis_make_request(task, db, key, true, function(err, n)
        if err then logger.errx(task, "hourly limit: %s", err) return end
        n = tonumber(n)
        if n == 2 then
          task:set_pre_result("reject", "This domain has sent more mail than it may in one hour", "xpanel")
        elseif n == 1 then -- the sending program keeps it and tries again
          task:set_pre_result("soft reject", "This domain has reached its mail limit for this hour, try again later", "xpanel")
        end
      end, "EVAL", { count, "2", key, key .. ":over", tostring(#rcpts), tostring(limit), tostring(math.floor(limit * (conf.percent or 125) / 100)),
        (task:get_message_id() or "") .. task:get_digest() })
    end,
  })
end

rspamd_config:register_symbol({
  name = "XPANEL_POLICY", type = "postfilter", priority = 8,
  callback = function(task)
    if own(task) then
      local max = conf.out_score or 0
      local r = task:get_metric_result()
      if max > 0 and r and (r.score or 0) >= max then
        task:set_pre_result({ action = "reject", message = "This message looks like spam and was not sent", module = "xpanel" })
      end
      return
    end
    if is_trusted(task) then return end
    if conf.dkim_reject and task:has_symbol("R_DKIM_REJECT") then
      task:set_pre_result({ action = "reject", message = "The DKIM signature of this message is not valid", module = "xpanel" })
      return
    end
    local country = task:get_mempool():get_variable("country")
    if country and blocked[country] then
      task:set_pre_result({ action = "reject", message = "Mail from your country is not accepted here", module = "xpanel" })
      return
    end
    if (conf.prefix or "") ~= "" then
      local r = task:get_metric_result()
      if r and r.action == "add header" then
        local subject = task:get_subject() or ""
        if subject:sub(1, #conf.prefix) ~= conf.prefix then
          task:set_milter_reply({ remove_headers = { Subject = 0 }, add_headers = { Subject = util.mime_header_encode(conf.prefix .. " " .. subject) } })
        end
      end
    end
  end,
})
