"""Minimal ACME v2 stub for the Velez e2e ACME scenario.

Not a certificate authority: it accepts every JWS request without
verification, marks the http-01 challenge valid immediately, and hands out a
canned leaf certificate (for the fixed e2e domain) at finalize time. Served
over TLS with a self-signed certificate - the cron's certbot command passes
--no-verify-ssl. Stands in for letsencrypt/pebble, which the e2e DinD daemon
cannot pull (Docker Hub denies the letsencrypt/* namespace on this network).
"""

import base64
import json
import secrets
import ssl
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

# Canned certificate chain handed out at finalize: a leaf for the fixed e2e
# domain signed by the embedded test CA.
LEAF_CERT = """-----BEGIN CERTIFICATE-----
MIIC1TCCAb2gAwIBAgIJAIxJxs3mhuC4MA0GCSqGSIb3DQEBCwUAMBwxGjAYBgNV
BAMMEXZlbGV6LWUyZS1zdHViLWNhMCAXDTI2MTIwNzEyMTQwMFoYDzIwNTYxMTI5
MTIxNDAwWjAYMRYwFAYDVQQDDA1hY21lLWUyZS50ZXN0MIIBIjANBgkqhkiG9w0B
AQEFAAOCAQ8AMIIBCgKCAQEAwuf8vor44d5BxdsjOBQ7QdlgctpmFGCx/x8rIxjG
sEpRiLBeRB+tRrJ3Tf+Av2Z/pbqLYiXGmRgXAoaTPYjHddSGqNTyha34j7e6AR8A
fAfvQLn3O5agl2u07W47NNQXqCJxeOq7U7r+k2Svk4l91E11Y+6vfWKFXC699Mvf
ZENM5QKCKIkzd3LEVainb3SVYJnI9O+OfEJ8sCyzwtoA5cxc1xPQXFCk5s2LDhqn
1fQghRPJlxwoOdNiD+fpMrlS4orTwOjhP5L+oV1C+1Bl1ocTLK2/NCGMt6aZ8J5y
nsLQue5E4lkGtylaOPIOdT0dBSntn9bklUq3Am9ZukCKyQIDAQABoxwwGjAYBgNV
HREEETAPgg1hY21lLWUyZS50ZXN0MA0GCSqGSIb3DQEBCwUAA4IBAQBcwbwZsslL
vJH8WwPSAU8RuuNJkDkNAzfvxHxVngu/cC3uDyGhDJNYTMXs6GUk5mHlvNlbisr4
vuJk1pqSGrRRTA23p0GTra3zstGjjHnvksjeC+0wAojwcKUZ9CCpV84+Rf0V/fqE
M+v4YThmdRTlXelZtY/43+EMvE5vOJIl3JlX612bzWDnb3GVRI94kxFu3MztBLkf
ZdbmoTzeDbFD9bkdwA/DMgWWqO6pX+1tAPaXupbeKZW0eTUZyEfAibywtnxmtSls
J9sHJsST1ERnKvZqBR/pA4Bc/byjHJQ2gCZZMP/wZlucGYl8i2rqTnaUGfQjyYHX
dGW50B3vXu8U
-----END CERTIFICATE-----"""

CA_CERT = """-----BEGIN CERTIFICATE-----
MIICtjCCAZ4CCQCrIo3Fyf2EqTANBgkqhkiG9w0BAQsFADAcMRowGAYDVQQDDBF2
ZWxlei1lMmUtc3R1Yi1jYTAgFw0yNjEyMDcxMjE0MDBaGA8yMDU2MTEyOTEyMTQw
MFowHDEaMBgGA1UEAwwRdmVsZXotZTJlLXN0dWItY2EwggEiMA0GCSqGSIb3DQEB
AQUAA4IBDwAwggEKAoIBAQCy/ArDs7mb+rVPRBFYr27cF5T0jVUSsUGsdKJGuKkk
kbjFxIbL/CcwZZfCMvX410TVa0zgfJyCCtPP5fVFjvCuY0c0y9zp21bm0Q7q6sJL
7W2jJJrB0ROSXRK88K1ryAkQuwCMwYTRxdhuonKGgTdvprAroUK1cRtAtyyAZ+Nb
PFjFUv194Bx+tuVdk03RTRpLH4K10osV3oe/YfOleox4f7QaPS40C6kMUAE+o8wt
LDOwHmaxQiPQOWyXX57+aCsYo//8yyAP0nZ+yhTpnCgKpywqzqqBmcDo1V0yRw9Y
4zWAuyFlnbSJCCh85NfD3wpXG2f1OxjjN/8KaXrNcg5pAgMBAAEwDQYJKoZIhvcN
AQELBQADggEBAEBA8Sr1F2SEptxpFAEC3066YRV6928GLkxpffvRm1qRoLE3BTx5
pl/lssmz7Usn1HUq3xuJOQNrhO/MJIUfm+xxUTbhxk091pueVVHdnt+HDh8z6sQi
8AOMLuekQ/d4wcCDxt8cME/JF8NGT4Lp08sH9Zat6DqjREsWSVlAKiqQCevMACdV
H0gXtiEabdu2dVGDzwe5XWntqr53yq9umJpbPoHOiPS/HBK4cvbepOfFlYAj7LT6
B+u3ASkoZ5w4lJPcQwF28Za2nMz3hZICH+xADE5/e3VRdPHzMHR0y23anfLLCYOq
PC9r6xUkkQnpEQqOhJuaqTVG35EBIT362jU=
-----END CERTIFICATE-----"""

# TLS identity of the stub server itself (self-signed, test-only).
STUB_KEY = """-----BEGIN PRIVATE KEY-----
MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQCp63Rdhk71s0e5
/6YcQpf8evYN/0VNa6iNAnXjbuuGDWnMLAZSyzELZp6I3IctYUsFTvyGJONq4ZU8
Rq3RiXyGkEXc76z/8L0ET15hPK6uDu9GsqtdD1uJq6zAxGBttoCZ7yRuQKI73GOZ
IIkQwm2pcdZMm21M7iAkS2CUbFNLmrUDjZtoDehJY8YbQeNB3FaZjbWaekCeH549
gszq4fvjwbFbUBgAEZ++xwNO9jhpcZprPgLa5cDohYv77f3PI/ncTxmow1pVMNS6
5eX1vll7FFT6AAQ2ApkOzrzG94cqcfkUKBKbnwwDcJkcyRlCIbH2+jDiGwcDr6Ai
QHodVKM7AgMBAAECggEBAKiWSvML8cWHJfAd/LJnRCKl4QEMN7dTzHxzZ4HKqHVt
U33WZEO7BCMaosqJerkEoglXT+bMLLL7tDSEr6qI7XsZI6fMSOn68Z6YHLz/FxTt
DmwnkywWs6yJHzJ25HGWNEwGYC/fgtc/l7Xy+Ose7OzEXGnPgAdm747zFpTMUWxd
KRZ6yXh7fqP5FJ6ATI16toRmibdHyiq/vnqLyviKotfPBoGZmjMxhZ1d7lIYRGgX
6QspSLsOZjEjp308sVDcNaQBilDxjuiDjSuT/qXNuv+85+eT8qdg8t9abXqp0HPu
2oIc8VZntr/QcLaQ3J0ozJ6Nw4/h581vXxIm2xN/vhECgYEA3NqWDTQi66anFJMF
ZB+OqcL029PFXqozyHVdjk5hO674EF8rPfeXdPOBmNILguuBNBNCQneombIQXuMf
gT2L7drmSYZt34zxipq+IjDCeDNHG+kTS9Lu54i4VHPpoivNOTnjN7+uuQmTWVYd
mJwtXoMOrVJfZysEiF3eNK4pfzkCgYEAxPXaQIgAhKjZOBpSUc+z4qlXGulp7U0f
rXEEYDqI0wAA/JocSxU4/F5ZmkCbQ8q7+SYYdALY3P4wkv8c0PsyI0nZzDkDDL+t
qJxdgTvatQCapRHewy9jgzkAot1Fk3WBogqQLlrotY/ktC/w4X8B3c7RR+B7+Z02
xy1duBWPwhMCgYBvyx3ldRywGF2+5mT2N5sph4wWsm3X62Pm9rHy1O4XHgxnjSUA
axH5m0FgsAIvtTJjv9PsfVGU6zOqNGHAM/1e201yrl9zp46k0IuqFvB5k8tM74Bb
A1z3Spez+DCtbGqnqwu/LoItHBHASP0WQQgeLU0Cow2z1Wyn8owGMprC0QKBgBs0
Sfz3y/qGx9nz6MLcCWCZOyrAap0YNfPi1FPmQdfC/F/neVj1iXVyIrYnjkqCygvT
szTy37lGcrca/YPv7jDplmeayE0OfJH5ZwDen4q4lqOOIFKdTQVm7iuQnHeNl2Ym
R1vfupy5T0GEDaVXwY49brKa0wTbLiG8pmEyuTR5AoGANYOWIJ+tjMaokBxdCPZ4
bmgWlLYJmraivSdB/WPAfZxQsogIhmeYwgmiUAWWzn/mfuvgXQiQLU7rqQYTkB4Z
o2yB2YiUPtJVag4j1Z9B6Q6m8b1fwyxevyPFAbazYfH1UaJNWrpFeRBqfv2Qfxvv
jrRgTw9ersdXaZloTwkgM9I=
-----END PRIVATE KEY-----"""

STUB_CERT = """-----BEGIN CERTIFICATE-----
MIIC6DCCAdCgAwIBAgIJAIxJxs3mhuC3MA0GCSqGSIb3DQEBCwUAMBwxGjAYBgNV
BAMMEXZlbGV6LWUyZS1zdHViLWNhMCAXDTI2MTIwNzEyMTQwMFoYDzIwNTYxMTI5
MTIxNDAwWjAeMRwwGgYDVQQDDBN2ZWxlei1lMmUtYWNtZS1zdHViMIIBIjANBgkq
hkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAqet0XYZO9bNHuf+mHEKX/Hr2Df9FTWuo
jQJ1427rhg1pzCwGUssxC2aeiNyHLWFLBU78hiTjauGVPEat0Yl8hpBF3O+s//C9
BE9eYTyurg7vRrKrXQ9biauswMRgbbaAme8kbkCiO9xjmSCJEMJtqXHWTJttTO4g
JEtglGxTS5q1A42baA3oSWPGG0HjQdxWmY21mnpAnh+ePYLM6uH748GxW1AYABGf
vscDTvY4aXGaaz4C2uXA6IWL++39zyP53E8ZqMNaVTDUuuXl9b5ZexRU+gAENgKZ
Ds68xveHKnH5FCgSm58MA3CZHMkZQiGx9vow4hsHA6+gIkB6HVSjOwIDAQABoykw
JzAlBgNVHREEHjAcgglsb2NhbGhvc3SCCWFjbWUtc3R1YocEfwAAATANBgkqhkiG
9w0BAQsFAAOCAQEAmtVAlTEyAF0dPwp4/4Dvm12cI/q8gu4uOAzg0xT0Voj+PjFh
uvOzfWcwO5ctT77FsncfGVg2vSvauKNeQnL1o3y+L17OSzuD9A+MqW/lbQVy0w7W
IOVlENi40XCbXdb/y9/9SA/Fv/ep5aSSW6fK6n/frqALLzzHAm4B28zUOJFZNEAH
DmL24tjBon/0isFBcwKykdnqljZVPtCDe1EJuFe1F5qz2TpObj8LJaDLheXbjmu0
xBcW8GTbBbi+hB+v/ggNz0t9ISeJQzJj/qpZKlfq1F+9eD33Df7JiRpGHiguPjGS
vir/Eb8TT6CdcDEwpWFDU1QhdqwyprQ3rQSQnQ==
-----END CERTIFICATE-----"""


class AcmeStubHandler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *_args):
        pass

    def _send(self, code, obj, content_type="application/json", extra_headers=None, head_only=False):
        body = b"" if head_only else (obj if isinstance(obj, bytes) else json.dumps(obj).encode())
        self.send_response(code)
        self.send_header("Content-Type", content_type)
        self.send_header("Replay-Nonce", secrets.token_hex(16))
        self.send_header("Content-Length", str(len(body)))
        for key, value in extra_headers or []:
            self.send_header(key, value)
        self.end_headers()
        if not head_only:
            self.wfile.write(body)

    def _jws_payload(self):
        length = int(self.headers.get("Content-Length", 0) or 0)
        raw = self.rfile.read(length) if length else b""
        if not raw:
            return {}
        jws = json.loads(raw)
        payload = jws.get("payload", "")
        if not payload:
            return {}
        padded = payload + "=" * (-len(payload) % 4)
        return json.loads(base64.urlsafe_b64decode(padded))

    def _url(self, path):
        return "https://" + self.headers["Host"] + path

    def do_HEAD(self):
        self._send(200, {}, head_only=True)

    def do_GET(self):
        if self.path in ("/dir", "/directory"):
            self._send(200, {
                "newNonce": self._url("/nonce"),
                "newAccount": self._url("/account"),
                "newOrder": self._url("/order"),
                "revokeCert": self._url("/revoke"),
                "keyChange": self._url("/key-change"),
                "meta": {},
            })
            return
        self._send(404, {"type": "about:blank", "detail": "not found"})

    def do_POST(self):
        payload = self._jws_payload()

        if self.path == "/account":
            account = self._url("/account/1")
            self._send(201, {"status": "valid", "orders": account + "/orders"},
                       extra_headers=[("Location", account)])
        elif self.path.startswith("/account/"):
            self._send(200, {"status": "valid", "orders": self._url("/account/1/orders")})
        elif self.path == "/order":
            order = self._url("/order/1")
            self._send(201, {
                "status": "pending",
                "identifiers": payload.get("identifiers", []),
                "authorizations": [order + "/authz"],
                "finalize": order + "/finalize",
            }, extra_headers=[("Location", order)])
        elif self.path.endswith("/order/1"):
            order = self._url("/order/1")
            self._send(200, {
                "status": "valid",
                "identifiers": payload.get("identifiers", []),
                "authorizations": [order + "/authz"],
                "finalize": order + "/finalize",
                "certificate": order + "/cert",
            })
        elif self.path.endswith("/authz"):
            identifiers = payload.get("identifiers") or [{"type": "dns", "value": "acme-e2e.test"}]
            self._send(200, {
                "status": "valid",
                "identifier": identifiers[0],
                "challenges": [{
                    "type": "http-01",
                    "url": self._url("/chall/1"),
                    "token": "dmVsZXotZTJlLXN0dWItdG9rZW4tMDEyMzQ1Njc4OQ",
                    "status": "valid",
                }],
            })
        elif self.path.endswith("/chall/1"):
            self._send(200, {
                "type": "http-01",
                "url": self._url("/chall/1"),
                "token": "dmVsZXotZTJlLXN0dWItdG9rZW4tMDEyMzQ1Njc4OQ",
                "status": "valid",
            }, extra_headers=[("Link", '<' + self._url("/order/1/authz") + '>;rel="up"')])
        elif self.path.endswith("/finalize"):
            order = self._url("/order/1")
            self._send(200, {
                "status": "valid",
                "identifiers": payload.get("identifiers", []),
                "authorizations": [order + "/authz"],
                "finalize": order + "/finalize",
                "certificate": order + "/cert",
            })
        elif self.path.endswith("/cert"):
            self._send(200, (LEAF_CERT + "\n" + CA_CERT + "\n").encode(),
                       content_type="application/pem-certificate-chain")
        else:
            self._send(404, {"type": "about:blank", "detail": "not found"})


def main():
    port = int(sys.argv[1]) if len(sys.argv) > 1 else 14000
    workdir = sys.argv[2] if len(sys.argv) > 2 else "/stub"

    with open(workdir + "/stub.crt", "w") as handle:
        handle.write(STUB_CERT + "\n")
    with open(workdir + "/stub.key", "w") as handle:
        handle.write(STUB_KEY + "\n")

    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain(workdir + "/stub.crt", workdir + "/stub.key")

    server = ThreadingHTTPServer(("0.0.0.0", port), AcmeStubHandler)
    server.socket = context.wrap_socket(server.socket, server_side=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
