// SPDX-License-Identifier: AGPL-3.0-only OR CC-BY-NC-SA-4.0
// Copyright (C) 2026 Librescoot Contributors

// Writes fixture.mdb in the 32-bit ARM layout the scooters use. Build against
// the LMDB 0.9 sources and run under qemu-user:
//
//   arm-linux-gnueabihf-gcc -static -O2 -I$LMDB gen.c $LMDB/mdb.c $LMDB/midl.c -o gen -lpthread
//   qemu-arm-static ./gen fixture.mdb && rm fixture.mdb-lock

#include <stdio.h>
#include <string.h>
#include "lmdb.h"

#define CHECK(x) do { int rc = (x); if (rc) { fprintf(stderr, "%s: %s\n", #x, mdb_strerror(rc)); return 1; } } while (0)

static int put(MDB_txn *txn, MDB_dbi dbi, const char *k, const void *v, size_t vlen)
{
	MDB_val key = { strlen(k), (void *)k };
	MDB_val val = { vlen, (void *)v };
	return mdb_put(txn, dbi, &key, &val, 0);
}

int main(int argc, char **argv)
{
	MDB_env *env;
	MDB_txn *txn;
	MDB_dbi dbi;
	char key[32], val[64];
	static char big[10000];
	const char *state = "{\"Version\":1,\"ArtifactName\":\"fixture-2\",\"InState\":\"Before_ArtifactCommit_Enter\"}";

	if (argc != 2)
		return 2;

	CHECK(mdb_env_create(&env));
	CHECK(mdb_env_set_mapsize(env, 1 << 20));
	CHECK(mdb_env_open(env, argv[1], MDB_NOSUBDIR, 0644));

	CHECK(mdb_txn_begin(env, NULL, 0, &txn));
	CHECK(mdb_dbi_open(txn, NULL, 0, &dbi));
	for (int i = 0; i < 500; i++) {
		snprintf(key, sizeof(key), "key-%04d", i);
		snprintf(val, sizeof(val), "value-%04d-padding-padding-padding", i);
		CHECK(put(txn, dbi, key, val, strlen(val)));
	}
	for (size_t i = 0; i < sizeof(big); i++)
		big[i] = 'a' + i % 26;
	CHECK(put(txn, dbi, "big-value", big, sizeof(big)));
	CHECK(put(txn, dbi, "artifact-name", "fixture-1", 9));
	CHECK(mdb_txn_commit(txn));

	CHECK(mdb_txn_begin(env, NULL, 0, &txn));
	CHECK(put(txn, dbi, "artifact-name", "fixture-2", 9));
	CHECK(put(txn, dbi, "standalone-state", state, strlen(state)));
	CHECK(mdb_txn_commit(txn));

	mdb_env_close(env);
	return 0;
}
