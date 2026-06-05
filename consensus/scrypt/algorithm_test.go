// Copyright 2024 The go-ethereum Authors
// This file is part of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The go-ethereum library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see <http://www.gnu.org/licenses/>.

package scrypt

import (
	"encoding/hex"
	"testing"

	xscrypt "golang.org/x/crypto/scrypt"
)

// TestScryptRFC7914 verifies that Go's golang.org/x/crypto/scrypt implementation
// produces outputs matching the test vectors published in RFC 7914 Section 12.
// This proves the underlying scrypt library is correct on this platform.
//
// Source: https://datatracker.ietf.org/doc/html/rfc7914#section-12
// These vectors are the canonical reference for scrypt correctness. Any deviation
// means either the library is broken or the test data is wrong — both of which
// must be investigated before proceeding to mining.
func TestScryptRFC7914(t *testing.T) {
	tests := []struct {
		name   string
		P      string // password
		S      string // salt
		N      int
		r      int
		p      int
		dkLen  int
		expect string // hex-encoded expected output
	}{
		{
			// RFC 7914 Section 12, vector 1
			name:  "RFC7914-vec1-empty",
			P:     "",
			S:     "",
			N:     16,
			r:     1,
			p:     1,
			dkLen: 64,
			expect: "77d6576238657b203b19ca42c18a0497" +
				"f16b4844e3074ae8dfdffa3fede21442" +
				"fcd0069ded0948f8326a753a0fc81f17" +
				"e8d3e0fb2e0d3628cf35e20c38d18906",
		},
		{
			// RFC 7914 Section 12, vector 2
			// This is the only RFC vector that uses N=1024, though r and p differ
			// from Litecoin's. It exercises the same N cost factor our chain uses.
			name:  "RFC7914-vec2-N1024-r8-p16",
			P:     "password",
			S:     "NaCl",
			N:     1024,
			r:     8,
			p:     16,
			dkLen: 64,
			expect: "fdbabe1c9d34720078" +
				"56e7190d01e9fe7c6ad7cbc8237830e7737663" +
				"4b3731622eaf30d92e22a3886ff109279d9830" +
				"dac727afb94a83ee6d8360cbdfa2cc0640",
		},
		{
			// RFC 7914 Section 12, vector 3
			name:  "RFC7914-vec3-N16384-r8-p1",
			P:     "pleaseletmein",
			S:     "SodiumChloride",
			N:     16384,
			r:     8,
			p:     1,
			dkLen: 64,
			expect: "7023bdcb3afd7348461c06cd81fd38eb" +
				"fda8fbba904f8e3ea9b543f6545da1f2" +
				"d5432955613f0fcf62d49705242a9af9" +
				"e61e85dc0d651e40dfcf017b45575887",
		},
		// RFC 7914 vector 4 (N=1048576) is intentionally omitted because it
		// requires ~1 GB of RAM and several seconds to compute. The three
		// vectors above are sufficient to prove the library is correct.
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := xscrypt.Key([]byte(tt.P), []byte(tt.S), tt.N, tt.r, tt.p, tt.dkLen)
			if err != nil {
				t.Fatalf("scrypt.Key returned error: %v", err)
			}
			got := hex.EncodeToString(result)
			if got != tt.expect {
				t.Errorf("scrypt output mismatch\n  got:    %s\n  expect: %s", got, tt.expect)
			}
		})
	}
}

// TestScryptHash verifies that our scryptHash wrapper function (which hardcodes
// Litecoin-compatible parameters N=1024, r=1, p=1, dkLen=32 and uses the input
// as both password and salt) produces the same output as a direct call to
// xscrypt.Key with those exact parameters.
//
// This is a transitivity test:
//   - TestScryptRFC7914 proves xscrypt.Key matches RFC 7914 (library is correct)
//   - TestScryptHash proves scryptHash calls xscrypt.Key with the right params
//   - Together they prove scryptHash produces correct Litecoin-compatible hashes
//
// The test uses several different inputs to exercise the function with varying
// data. The expected outputs are computed inline via xscrypt.Key as the
// reference — this is safe because the RFC test above already proved the
// library produces correct results.
func TestScryptHash(t *testing.T) {
	inputs := [][]byte{
		// Empty input (edge case)
		{},
		// Short input
		[]byte("test"),
		// 32-byte input (typical hash-sized input, like a block header hash)
		{0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07,
			0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f,
			0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17,
			0x18, 0x19, 0x1a, 0x1b, 0x1c, 0x1d, 0x1e, 0x1f},
		// 80-byte input (Litecoin block header size — the actual input size
		// used in production Scrypt PoW mining)
		make([]byte, 80),
	}

	for i, input := range inputs {
		// Compute the expected output using a direct xscrypt.Key call with our
		// exact Litecoin parameters. This is the reference oracle.
		expected, err := xscrypt.Key(input, input, scryptN, scryptR, scryptP, scryptKeyLen)
		if err != nil {
			t.Fatalf("input %d: reference xscrypt.Key returned error: %v", i, err)
		}

		// Compute the output using our wrapper function.
		got, err := scryptHash(input)
		if err != nil {
			t.Fatalf("input %d: scryptHash returned error: %v", i, err)
		}

		// Verify the wrapper produces the same output as the direct call.
		if hex.EncodeToString(got) != hex.EncodeToString(expected) {
			t.Errorf("input %d: scryptHash output mismatch\n  got:    %s\n  expect: %s",
				i, hex.EncodeToString(got), hex.EncodeToString(expected))
		}

		// Verify the output length is exactly scryptKeyLen (32 bytes).
		if len(got) != scryptKeyLen {
			t.Errorf("input %d: output length = %d, want %d", i, len(got), scryptKeyLen)
		}
	}
}

// TestScryptHashDeterministic verifies that scryptHash is deterministic — calling
// it twice with the same input produces the same output. This is a fundamental
// property required for PoW: a miner must be able to reproduce the hash to prove
// the work was done, and a verifier must get the same result when re-hashing.
func TestScryptHashDeterministic(t *testing.T) {
	input := []byte("determinism check for Zero Chill Units scrypt PoW")

	result1, err := scryptHash(input)
	if err != nil {
		t.Fatalf("first call returned error: %v", err)
	}

	result2, err := scryptHash(input)
	if err != nil {
		t.Fatalf("second call returned error: %v", err)
	}

	if hex.EncodeToString(result1) != hex.EncodeToString(result2) {
		t.Errorf("scryptHash is not deterministic\n  call 1: %s\n  call 2: %s",
			hex.EncodeToString(result1), hex.EncodeToString(result2))
	}
}

// TestScryptParameters verifies that the Litecoin-compatible parameter constants
// exported by this package have the expected values. This is a safety net: if
// someone accidentally modifies the constants, this test will catch it before
// any blocks are mined with wrong parameters.
func TestScryptParameters(t *testing.T) {
	if scryptN != 1024 {
		t.Errorf("scryptN = %d, want 1024", scryptN)
	}
	if scryptR != 1 {
		t.Errorf("scryptR = %d, want 1", scryptR)
	}
	if scryptP != 1 {
		t.Errorf("scryptP = %d, want 1", scryptP)
	}
	if scryptKeyLen != 32 {
		t.Errorf("scryptKeyLen = %d, want 32", scryptKeyLen)
	}
}
