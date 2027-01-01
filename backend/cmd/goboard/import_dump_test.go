package main

import (
	"io"
	"strings"
	"testing"
)

func TestStripDefinerClauses(t *testing.T) {
	input := "CREATE DEFINER=`old`@`localhost` PROCEDURE p() SELECT 1;\n" +
		"/*!50017 DEFINER=`old`@`localhost`*/\n" +
		"/*!50013 DEFINER=`old`@`localhost` SQL SECURITY DEFINER */\n" +
		"INSERT INTO t VALUES ('DEFINER=`old`@`localhost`');\n" +
		"CREATE TABLE t (id int);"
	body, err := io.ReadAll(stripDefinerClauses(strings.NewReader(input)))
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)
	if strings.Contains(got, "DEFINER=`old`@`localhost`") && strings.Contains(got, "CREATE DEFINER") {
		t.Fatalf("DDL definer was not stripped:\n%s", got)
	}
	if !strings.Contains(got, "CREATE PROCEDURE p() SELECT 1;") {
		t.Fatalf("procedure DDL was damaged:\n%s", got)
	}
	if !strings.Contains(got, "/*!50017 */") {
		t.Fatalf("version-comment definer was not stripped:\n%s", got)
	}
	if !strings.Contains(got, "/*!50013 SQL SECURITY DEFINER */") {
		t.Fatalf("view definer was not stripped without touching SQL SECURITY DEFINER:\n%s", got)
	}
	if !strings.Contains(got, "INSERT INTO t VALUES ('DEFINER=`old`@`localhost`');") {
		t.Fatalf("INSERT data was rewritten:\n%s", got)
	}
}
