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

// acquireWithTTLScript is SET NX that also reports why it failed.
//
// KEYS[1] is the key; ARGV[1] is the owner value; ARGV[2] is the lease as an integer number of milliseconds (it
// feeds PX; it is not a time.Duration).
//
// It returns -1 when it took the key. When the key is taken it returns the remaining lease in milliseconds, or
// -2 when there is no lease to report: the key has no expiry (PTTL -1). A key that vanished between the SET and
// the PTTL (PTTL -2) cannot happen on Redis 7+ (time is frozen for the duration of a script); it is folded into
// -2 defensively for older servers.
var acquireWithTTLScript = redis.NewScript(1, `
	if redis.call("SET", KEYS[1], ARGV[1], "NX", "PX", ARGV[2]) then
		return -1
	end
	local ttl = redis.call("PTTL", KEYS[1])
	if ttl < 0 then
		return -2
	end
	return ttl
`, "f466e52017ea03c130499934eb77030e731bf302")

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
