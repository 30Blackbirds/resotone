#!/usr/bin/env python3
"""Writes internal/accounts/common_passwords.txt, the passwords Resotone refuses.

  python3 scripts/gen-common-passwords.py xato-net-10-million-passwords-1000000.txt

The input is that file from SecLists (MIT), the one million most used passwords
of a public collection; internal/accounts/common_passwords.go has its address
and THIRD_PARTY_NOTICES its licence. Kept are the ones the length rule lets
through, in lower case, sorted and once each. Lines with an @ are left out:
they may be somebody's email address.
"""

import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
RULE = (ROOT / "internal/accounts/password.go").read_text(encoding="utf-8")
MIN = int(re.search(r"MinPasswordLen = (\d+)", RULE).group(1))

words = pathlib.Path(sys.argv[1]).read_text(encoding="utf-8").splitlines()
kept = {w.lower() for w in words if len(w) >= MIN and "@" not in w and w == w.strip()}
# In the order of the bytes, which is what Go's binary search compares.
out = "\n".join(sorted(kept, key=lambda w: w.encode())) + "\n"
(ROOT / "internal/accounts/common_passwords.txt").write_text(out, encoding="utf-8")
print(f"{len(kept)} passwords of at least {MIN} characters")
