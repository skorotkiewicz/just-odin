#+test
package main

import "core:testing"

@(test)
test_movement :: proc(t: ^testing.T) {
	testing.expect_value(t, move(20, -1, 1), 12)
	testing.expect_value(t, move(780, 1, 1), 788)
}
