package redsync

import "github.com/go-redsync/redsync/v4/redis"

var deleteScript = redis.NewScript(1, `
	local val = redis.call("GET", KEYS[1])
	if val == ARGV[1] then
		return redis.call("DEL", KEYS[1])
	elseif val == false then
		return -1
	else
		return 0
	end
`, "e950836ed1e694540c503ef9972b8de518044d3b")

var touchWithSetNXScript = redis.NewScript(1, `
	if redis.call("GET", KEYS[1]) == ARGV[1] then
		return redis.call("PEXPIRE", KEYS[1], ARGV[2])
	elseif redis.call("SET", KEYS[1], ARGV[1], "PX", ARGV[2], "NX") then
		return 1
	else
		return 0
	end
`, "b6b55c439e02c6f52ffb8be7ec8c0d0ac816ea79")

var touchScript = redis.NewScript(1, `
	if redis.call("GET", KEYS[1]) == ARGV[1] then
		return redis.call("PEXPIRE", KEYS[1], ARGV[2])
	else
		return 0
	end
`, "d75bb8b5bd13532ddedd17762e772346e39b321e")

// deleteAndNotifyScript is deleteScript that also publishes an empty message on the channel named ARGV[2] when
// it deletes, in the same script, so the release and its announcement are atomic.
//
// KEYS[1] is the key; ARGV[1] is the owner value; ARGV[2] is the channel name, redis.ReleaseChannel of the key's
// name.
var deleteAndNotifyScript = redis.NewScript(1, `
	local val = redis.call("GET", KEYS[1])
	if val == ARGV[1] then
		local n = redis.call("DEL", KEYS[1])
		redis.call("PUBLISH", ARGV[2], "")
		return n
	elseif val == false then
		return -1
	else
		return 0
	end
`, "e744127a6ac45161a443069908699647fefa7dd6")
