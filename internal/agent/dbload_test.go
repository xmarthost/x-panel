package agent

import (
	"io"
	"strings"
	"testing"
)

func TestWithoutDefiner(t *testing.T) {
	long := "INSERT INTO `a` VALUES ('" + strings.Repeat("x", 200<<10) + " DEFINER=`u`@`h`');\n"
	in := long + "/*!50013 DEFINER=`root`@`localhost` SQL SECURITY DEFINER */\n" +
		"/*!50003 CREATE*/ /*!50017 DEFINER=`a_b`@`%`*/ /*!50003 TRIGGER `t` BEFORE INSERT ON `b` FOR EACH ROW set new.i=1 */;;\n" +
		"CREATE DEFINER=`root`@`localhost` PROCEDURE `p`()\nselect 'DEFINER=`x`@`y`';"
	want := long + "/*!50013  SQL SECURITY DEFINER */\n" +
		"/*!50003 CREATE*/ /*!50017 */ /*!50003 TRIGGER `t` BEFORE INSERT ON `b` FOR EACH ROW set new.i=1 */;;\n" +
		"CREATE  PROCEDURE `p`()\nselect 'DEFINER=`x`@`y`';"
	got, err := io.ReadAll(withoutDefiner(strings.NewReader(in)))
	if err != nil || string(got) != want {
		t.Fatalf("%v\n%s", err, string(got)[len(long):])
	}
}
