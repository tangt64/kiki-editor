package main

import "testing"

func TestExecutionEvidence(t *testing.T) {
	input := `{"Action":"run","Test":"TestOne","Package":"demo"}
{"Action":"pass","Test":"TestOne","Package":"demo"}
{"Action":"skip","Test":"TestMissing","Package":"demo"}
{"Action":"run","Test":"TestTwo","Package":"demo"}
{"Action":"skip","Test":"TestTwo","Package":"demo"}
{"Action":"pass","Package":"demo"}`
	c := command{Action: "verify", Path: "demo.go"}
	result := executionResult(c, "candidate", input, false)
	if len(result.Tests) != 2 || result.Tests["TestOne"] != "pass" || result.Tests["TestTwo"] != "skip" {
		t.Fatal(result)
	}
	if executionResult(c, "x", input, true).Status != "검증 실패" {
		t.Fatal("failed package")
	}
	c.Path = "demo.js"
	if len(executionResult(c, "x", input, false).Tests) > 0 {
		t.Fatal("wrong language")
	}
}
