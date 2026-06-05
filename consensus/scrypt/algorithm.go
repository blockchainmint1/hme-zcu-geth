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
	xscrypt "golang.org/x/crypto/scrypt"
)

// Scrypt parameters compatible with Litecoin and the wider Scrypt-PoW ecosystem.
//
// These specific values are critical for Phase 4 (merge mining): the parent
// chain (Litecoin) hashes its own block headers using exactly these parameters,
// and our verification code in Phase 4 will recompute scrypt over the parent
// header. If our parameters do not match Litecoin's, the AuxPoW proof
// verification will reject every legitimately-mined block. They are checked
// against published Litecoin test vectors in algorithm_test.go (Phase 3b).
//
// Reference: Litecoin uses scrypt(N=1024, r=1, p=1, dkLen=32) per its original
// implementation by Charlie Lee in 2011, derived from Colin Percival's scrypt
// specification (RFC 7914).
const (
	// scryptN is the CPU/memory cost parameter. Must be a power of 2 greater
	// than 1. Litecoin uses 1024.
	scryptN = 1024

	// scryptR is the block size parameter. Litecoin uses 1.
	scryptR = 1

	// scryptP is the parallelization parameter. Litecoin uses 1.
	scryptP = 1

	// scryptKeyLen is the desired output length in bytes. Litecoin uses 32
	// (a 256-bit hash).
	scryptKeyLen = 32
)

// scryptHash computes the Litecoin-compatible scrypt hash of the given input.
// The same data is used as both the password and the salt arguments to
// xscrypt.Key, which is the unusual but standard convention for scrypt-as-PoW
// (it makes the hash a pure function of the input rather than requiring an
// independent salt). This matches Litecoin's behavior exactly.
//
// The xscrypt alias is necessary because the imported package
// golang.org/x/crypto/scrypt has the same final path component ("scrypt") as
// our own package, and Go does not allow an import to share its short name
// with the importing package.
//
// The returned slice is always exactly scryptKeyLen (32) bytes long when err
// is nil. An error is only returned if the scrypt parameters are invalid,
// which cannot happen with our hardcoded constants — but the error path is
// preserved so callers know to handle it for forward compatibility.
func scryptHash(input []byte) ([]byte, error) {
	return xscrypt.Key(input, input, scryptN, scryptR, scryptP, scryptKeyLen)
}
