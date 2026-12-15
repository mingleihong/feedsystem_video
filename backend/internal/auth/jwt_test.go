package auth

import "testing"

func TestGenerateTokenRotatesWithinSameSecond(t *testing.T) {
	first, err := GenerateToken(42, "viewer")
	if err != nil {
		t.Fatal(err)
	}
	second, err := GenerateToken(42, "viewer")
	if err != nil {
		t.Fatal(err)
	}
	firstClaims, err := ParseToken(first)
	if err != nil {
		t.Fatal(err)
	}
	secondClaims, err := ParseToken(second)
	if err != nil {
		t.Fatal(err)
	}
	if firstClaims.ID == "" || secondClaims.ID == "" || firstClaims.ID == secondClaims.ID || first == second {
		t.Fatal("access tokens must have distinct JWT IDs")
	}
}
