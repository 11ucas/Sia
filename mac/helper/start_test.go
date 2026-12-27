package helper

import "testing"

func TestFindJarMissing(t *testing.T) {
	_, err := FindJar()
	if err == nil {
		t.Skip("helper jar present")
	}
	if _, ok := err.(MissingJarError); !ok {
		t.Fatalf("%T %v", err, err)
	}
}
