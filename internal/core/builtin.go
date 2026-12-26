package core

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"time"
)

// builtinPattern is the names of the built-in variables, which have a value
// without anyone setting one. Any other name that starts with $ is no
// reference.
const builtinPattern = `\$(?:uuid|timestamp|isoTimestamp|randomInt)`

// maxRandomInt is the largest {{$randomInt}}; the smallest is 0.
const maxRandomInt = 1000

// Builtins makes the built-in variables of one send, by name, from its time
// and random bytes: a version 4 UUID, the seconds since 1970, the time in
// UTC and a whole number from 0 to 1000.
func Builtins(now time.Time, random [24]byte) map[string]string {
	id := random[:16]
	id[6] = id[6]&0x0f | 0x40 // version 4
	id[8] = id[8]&0x3f | 0x80 // the variant of RFC 9562
	return map[string]string{
		"$uuid":         fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]),
		"$timestamp":    strconv.FormatInt(now.Unix(), 10),
		"$isoTimestamp": now.UTC().Format("2006-01-02T15:04:05.000Z"),
		"$randomInt":    strconv.FormatUint(binary.BigEndian.Uint64(random[16:])%(maxRandomInt+1), 10),
	}
}
