"""Minimal gRPC-Web client for kagent SessionService calls whose request is one string field 1.
Usage: grpcweb.py URL METHOD_PATH STRING_ARG [force]   (Bearer token in env SP17_JWT)
"force" appends bool field 2 = true (DeleteSessionRequest.force).
Prints the response as a generic decoded protobuf tree (field numbers), plus grpc-status."""
import os, sys, struct, urllib.request

def varint(b, i):
    r = s = 0
    while True:
        x = b[i]; i += 1; r |= (x & 0x7f) << s; s += 7
        if x < 0x80: return r, i

def decode(b, depth=0):
    out, i = [], 0
    while i < len(b):
        key, i = varint(b, i); f, wt = key >> 3, key & 7
        if wt == 0: v, i = varint(b, i)
        elif wt == 2:
            n, i = varint(b, i); raw = b[i:i+n]; i += n
            try:
                v = raw.decode('utf-8')
                if not v.isprintable(): raise ValueError
            except Exception:
                try: v = decode(raw, depth+1)
                except Exception: v = raw.hex()
        elif wt == 1: v = struct.unpack('<q', b[i:i+8])[0]; i += 8
        elif wt == 5: v = struct.unpack('<i', b[i:i+4])[0]; i += 4
        else: raise ValueError('wire type %d' % wt)
        out.append((f, v))
    return out

url, path, arg = sys.argv[1:4]
a = arg.encode(); msg = b'\x0a' + bytes([len(a)]) + a
if sys.argv[4:5] == ['force']: msg += b'\x10\x01'
req = urllib.request.Request(url + path, data=b'\x00' + struct.pack('>I', len(msg)) + msg, method='POST',
    headers={'Content-Type': 'application/grpc-web+proto', 'X-Grpc-Web': '1',
             'Authorization': 'Bearer ' + os.environ['SP17_JWT']})
body = urllib.request.urlopen(req, timeout=20).read()
i = 0
while i < len(body):
    flag, n = body[i], struct.unpack('>I', body[i+1:i+5])[0]; frame = body[i+5:i+5+n]; i += 5 + n
    if flag & 0x80: print('trailers:', frame.decode().strip().replace('\r\n', '; '))
    else: print('message:', decode(frame))
