#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# Auth API Test Suite — Signalling_v2
# ─────────────────────────────────────────────────────────────────────────────
BASE="http://localhost:8080"
PASS=0; FAIL=0

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
CYAN='\033[0;36m'; BOLD='\033[1m'; NC='\033[0m'

section() { echo -e "\n${CYAN}${BOLD}══ $1 ══${NC}"; }
pass()    { PASS=$((PASS+1)); echo -e "  ${GREEN}✓${NC} $1"; }
fail()    { FAIL=$((FAIL+1)); echo -e "  ${RED}✗${NC} $1"; echo -e "    ${YELLOW}status=$STATUS body=$BODY${NC}"; }

# ── curl helpers ─────────────────────────────────────────────────────────────
req() {
  local METHOD=$1 URL=$2; shift 2
  local TMP; TMP=$(mktemp)
  STATUS=$(curl -s -o "$TMP" -w "%{http_code}" -X "$METHOD" "$URL" \
    -H "Content-Type: application/json" "$@")
  BODY=$(cat "$TMP"); rm -f "$TMP"
}
req_auth() {
  local METHOD=$1 URL=$2 TOKEN=$3; shift 3
  local TMP; TMP=$(mktemp)
  STATUS=$(curl -s -o "$TMP" -w "%{http_code}" -X "$METHOD" "$URL" \
    -H "Content-Type: application/json" \
    -H "Authorization: Bearer $TOKEN" "$@")
  BODY=$(cat "$TMP"); rm -f "$TMP"
}
jq_get() { echo "$1" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('$2',''))" 2>/dev/null || echo ""; }
jq_nested() { echo "$1" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('user',{}).get('$2',''))" 2>/dev/null || echo ""; }

echo -e "${BOLD}${CYAN}"
echo "╔══════════════════════════════════════════════════════════╗"
echo "║        Signalling_v2  Auth API  Test Suite               ║"
echo "╚══════════════════════════════════════════════════════════╝${NC}"

# ── 0. Health ─────────────────────────────────────────────────────────────────
section "0. Health"
req GET "$BASE/health"
[[ "$STATUS" == "200" ]] && pass "GET /health → 200" || fail "GET /health → $STATUS"

# ─── 1. Signup ────────────────────────────────────────────────────────────────
section "1. Signup"

req POST "$BASE/auth/signup" \
  -d '{"email":"alice@test.com","password":"Secret123!","firstName":"Alice","lastName":"Smith"}'
[[ "$STATUS" == "200" ]] && pass "Valid signup → 200" || fail "Valid signup → $STATUS"
AT=$(jq_get "$BODY" "accessToken")
RT=$(jq_get "$BODY" "refreshToken")
[[ -n "$AT"  ]] && pass "Access token returned"  || fail "No access token"
[[ -n "$RT"  ]] && pass "Refresh token returned" || fail "No refresh token"

req POST "$BASE/auth/signup" \
  -d '{"email":"alice@test.com","password":"Secret123!"}'
[[ "$STATUS" == "409" ]] && pass "Duplicate email → 409" || fail "Duplicate email → $STATUS"

req POST "$BASE/auth/signup" -d '{"email":"nopassword@test.com"}'
[[ "$STATUS" == "400" ]] && pass "Missing password → 400" || fail "Missing password → $STATUS"

req POST "$BASE/auth/signup" -d '{"email":"x@x.com","password":"tiny"}'
[[ "$STATUS" == "400" ]] && pass "Short password (<8 chars) → 400" || fail "Short password → $STATUS"

req POST "$BASE/auth/signup" -d '{"password":"Secret123!"}'
[[ "$STATUS" == "400" ]] && pass "Missing email → 400" || fail "Missing email → $STATUS"

req POST "$BASE/auth/signup" -d 'not-json'
[[ "$STATUS" == "400" ]] && pass "Invalid JSON body → 400" || fail "Invalid JSON → $STATUS"

# ─── 2. Login ────────────────────────────────────────────────────────────────
section "2. Login"

req POST "$BASE/auth/login" \
  -d '{"email":"alice@test.com","password":"Secret123!"}'
[[ "$STATUS" == "200" ]] && pass "Correct credentials → 200" || fail "Login → $STATUS"
LOGIN_AT=$(jq_get "$BODY" "accessToken")
LOGIN_RT=$(jq_get "$BODY" "refreshToken")
[[ -n "$LOGIN_AT" ]] && pass "Login returns access token"  || fail "Login: no access token"
[[ -n "$LOGIN_RT" ]] && pass "Login returns refresh token" || fail "Login: no refresh token"

req POST "$BASE/auth/login" \
  -d '{"email":"alice@test.com","password":"WrongPassword"}'
[[ "$STATUS" == "401" ]] && pass "Wrong password → 401" || fail "Wrong password → $STATUS"

req POST "$BASE/auth/login" \
  -d '{"email":"nobody@test.com","password":"Secret123!"}'
[[ "$STATUS" == "401" ]] && pass "Unknown email → 401" || fail "Unknown email → $STATUS"

req POST "$BASE/auth/login" \
  -d '{"email":"ALICE@TEST.COM","password":"Secret123!"}'
[[ "$STATUS" == "200" ]] && pass "Uppercase email (case-insensitive) → 200" || fail "Case-insensitive login → $STATUS"

req POST "$BASE/auth/login" -d '{"email":"alice@test.com"}'
[[ "$STATUS" == "401" ]] && pass "Login with no password → 401" || fail "Login no pwd → $STATUS"

# ─── 3. GET /auth/me ─────────────────────────────────────────────────────────
section "3. GET /auth/me"

req_auth GET "$BASE/auth/me" "$LOGIN_AT"
[[ "$STATUS" == "200" ]] && pass "Valid token → 200" || fail "GET /auth/me → $STATUS"
EMAIL=$(jq_nested "$BODY" "email")
[[ "$EMAIL" == "alice@test.com" ]] && pass "Returns correct email" || fail "Wrong email in /me: '$EMAIL'"

req GET "$BASE/auth/me"
[[ "$STATUS" == "401" ]] && pass "No token → 401" || fail "No token → $STATUS"

req_auth GET "$BASE/auth/me" "not.a.real.jwt"
[[ "$STATUS" == "401" ]] && pass "Fake token → 401" || fail "Fake token → $STATUS"

req GET "$BASE/auth/me" -H "Authorization: Token $LOGIN_AT"
[[ "$STATUS" == "401" ]] && pass "Wrong scheme (Token vs Bearer) → 401" || fail "Wrong scheme → $STATUS"

# ─── 4. PATCH /auth/me ───────────────────────────────────────────────────────
section "4. PATCH /auth/me (update profile)"

req_auth PATCH "$BASE/auth/me" "$LOGIN_AT" \
  -d '{"firstName":"Alicia","lastName":"Jones"}'
[[ "$STATUS" == "200" ]] && pass "Update names → 200" || fail "PATCH /auth/me → $STATUS"
FNAME=$(jq_nested "$BODY" "firstName")
[[ "$FNAME" == "Alicia" ]] && pass "firstName updated to 'Alicia'" || fail "firstName wrong: '$FNAME'"

req_auth PATCH "$BASE/auth/me" "$LOGIN_AT" -d '{}'
[[ "$STATUS" == "400" ]] && pass "Empty update body → 400" || fail "Empty body → $STATUS"

req PATCH "$BASE/auth/me" -d '{"firstName":"Hacker"}'
[[ "$STATUS" == "401" ]] && pass "PATCH /me without token → 401" || fail "PATCH no token → $STATUS"

# ─── 5. Token Refresh ────────────────────────────────────────────────────────
section "5. Token Refresh"

req POST "$BASE/auth/refresh" -d "{\"refreshToken\":\"$LOGIN_RT\"}"
[[ "$STATUS" == "200" ]] && pass "Valid refresh token → 200" || fail "Refresh → $STATUS"
NEW_AT=$(jq_get "$BODY" "accessToken")
NEW_RT=$(jq_get "$BODY" "refreshToken")
[[ -n "$NEW_AT" ]] && pass "New access token issued"            || fail "No new access token"
[[ -n "$NEW_RT" ]] && pass "New refresh token issued (rotation)" || fail "No new refresh token"
[[ "$NEW_RT" != "$LOGIN_RT" ]] && pass "Refresh token rotated (new != old)" || fail "Token NOT rotated"

# Replay attack — old token must be dead
req POST "$BASE/auth/refresh" -d "{\"refreshToken\":\"$LOGIN_RT\"}"
[[ "$STATUS" == "401" ]] && pass "Replayed (old) refresh token → 401" || fail "Replayed token still works → $STATUS"

req POST "$BASE/auth/refresh" -d '{"refreshToken":"fakefakefake"}'
[[ "$STATUS" == "401" ]] && pass "Fake refresh token → 401" || fail "Fake refresh → $STATUS"

req POST "$BASE/auth/refresh" -d '{}'
[[ "$STATUS" == "400" ]] && pass "Missing refreshToken field → 400" || fail "Missing refreshToken → $STATUS"

# ─── 6. Change Password ──────────────────────────────────────────────────────
section "6. Change Password"

req_auth PATCH "$BASE/auth/me/password" "$NEW_AT" \
  -d '{"oldPassword":"Secret123!","newPassword":"NewPass456!"}'
[[ "$STATUS" == "200" ]] && pass "Change password (correct old) → 200" || fail "Change password → $STATUS"

req POST "$BASE/auth/login" \
  -d '{"email":"alice@test.com","password":"NewPass456!"}'
[[ "$STATUS" == "200" ]] && pass "Login with new password → 200" || fail "Login new pwd → $STATUS"
AFTER_PWD_AT=$(jq_get "$BODY" "accessToken")
AFTER_PWD_RT=$(jq_get "$BODY" "refreshToken")

req POST "$BASE/auth/login" \
  -d '{"email":"alice@test.com","password":"Secret123!"}'
[[ "$STATUS" == "401" ]] && pass "Old password rejected after change → 401" || fail "Old pwd still works → $STATUS"

req_auth PATCH "$BASE/auth/me/password" "$AFTER_PWD_AT" \
  -d '{"oldPassword":"WRONG","newPassword":"Another789!"}'
[[ "$STATUS" == "401" ]] && pass "Wrong old password → 401" || fail "Wrong old pwd → $STATUS"

req_auth PATCH "$BASE/auth/me/password" "$AFTER_PWD_AT" \
  -d '{"oldPassword":"NewPass456!","newPassword":"abc"}'
[[ "$STATUS" == "400" ]] && pass "New password too short → 400" || fail "Short new pwd → $STATUS"

req PATCH "$BASE/auth/me/password" -d '{"oldPassword":"x","newPassword":"NewPass456!"}'
[[ "$STATUS" == "401" ]] && pass "Change password without token → 401" || fail "No token pwd change → $STATUS"

# ─── 7. Logout (single device) ───────────────────────────────────────────────
section "7. Logout (single device)"

req_auth POST "$BASE/auth/logout" "$AFTER_PWD_AT" \
  -d "{\"refreshToken\":\"$AFTER_PWD_RT\"}"
[[ "$STATUS" == "200" ]] && pass "Logout with refresh token → 200" || fail "Logout → $STATUS"

req POST "$BASE/auth/refresh" -d "{\"refreshToken\":\"$AFTER_PWD_RT\"}"
[[ "$STATUS" == "401" ]] && pass "Revoked refresh token rejected → 401" || fail "Token still valid after logout → $STATUS"

# Logout with no refresh token (still ok — just revokes nothing)
req_auth POST "$BASE/auth/logout" "$AFTER_PWD_AT" -d '{}'
[[ "$STATUS" == "200" ]] && pass "Logout without body → 200 (graceful)" || fail "Logout empty body → $STATUS"

# ─── 8. Logout All ───────────────────────────────────────────────────────────
section "8. Logout-All (all sessions)"

# Create two fresh sessions
req POST "$BASE/auth/login" -d '{"email":"alice@test.com","password":"NewPass456!"}'
S1_AT=$(jq_get "$BODY" "accessToken"); S1_RT=$(jq_get "$BODY" "refreshToken")

req POST "$BASE/auth/login" -d '{"email":"alice@test.com","password":"NewPass456!"}'
S2_AT=$(jq_get "$BODY" "accessToken"); S2_RT=$(jq_get "$BODY" "refreshToken")

req_auth POST "$BASE/auth/logout-all" "$S1_AT"
[[ "$STATUS" == "200" ]] && pass "POST /auth/logout-all → 200" || fail "Logout-all → $STATUS"

req POST "$BASE/auth/refresh" -d "{\"refreshToken\":\"$S1_RT\"}"
[[ "$STATUS" == "401" ]] && pass "Session 1 refresh dead after logout-all → 401" || fail "S1 still alive → $STATUS"

req POST "$BASE/auth/refresh" -d "{\"refreshToken\":\"$S2_RT\"}"
[[ "$STATUS" == "401" ]] && pass "Session 2 refresh dead after logout-all → 401" || fail "S2 still alive → $STATUS"

req POST "$BASE/auth/logout-all"
[[ "$STATUS" == "401" ]] && pass "Logout-all without token → 401" || fail "No token logout-all → $STATUS"

# ─── 9. User Isolation ───────────────────────────────────────────────────────
section "9. User Isolation"

req POST "$BASE/auth/signup" \
  -d '{"email":"bob@test.com","password":"BobPass123!"}'
[[ "$STATUS" == "200" ]] && pass "Second user (bob) signup → 200" || fail "Bob signup → $STATUS"
BOB_AT=$(jq_get "$BODY" "accessToken")

req_auth GET "$BASE/auth/me" "$BOB_AT"
BOB_EMAIL=$(jq_nested "$BODY" "email")
[[ "$BOB_EMAIL" == "bob@test.com" ]]  && pass "Bob /me returns bob's email" || fail "Bob /me wrong email: '$BOB_EMAIL'"

# Bob's token should not expose Alice's data  
ALICE_EMAIL=$(jq_nested "$BODY" "email")
[[ "$ALICE_EMAIL" != "alice@test.com" ]] && pass "Bob's token doesn't return Alice's data" || fail "Data leak: Bob sees Alice's email"

# ─── Summary ─────────────────────────────────────────────────────────────────
TOTAL=$((PASS+FAIL))
echo -e "\n${BOLD}══════════════════════════════════════════════════════════${NC}"
printf "${BOLD}  Results:  ${GREEN}%d passed${NC}  /  ${RED}%d failed${NC}  /  %d total\n" $PASS $FAIL $TOTAL
echo -e "${BOLD}══════════════════════════════════════════════════════════${NC}\n"
if [[ $FAIL -eq 0 ]]; then
  echo -e "${GREEN}${BOLD}  ✓ ALL TESTS PASSED${NC}\n"
else
  echo -e "${RED}${BOLD}  ✗ $FAIL TEST(S) FAILED${NC}\n"
fi
exit $FAIL
