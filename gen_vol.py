import json
with open("vol.jsonl", "w", encoding="utf-8", newline="\n") as f:
    n = 1
    for i in range(12000):
        f.write(json.dumps({"id": n, "op": "put", "key": i, "value": "v%d" % i}) + "\n"); n += 1
    for i in range(0, 12000, 2):
        f.write(json.dumps({"id": n, "op": "put", "key": i, "value": "novo%d" % i}) + "\n"); n += 1
    for i in range(0, 12000, 3):
        f.write(json.dumps({"id": n, "op": "delete", "key": i}) + "\n"); n += 1
    f.write(json.dumps({"id": n, "op": "verify"}) + "\n")
with open("g.jsonl", "w", encoding="utf-8", newline="\n") as f:
    f.write('{"id":1,"op":"get","key":4}\n{"id":2,"op":"get","key":3}\n{"id":3,"op":"get","key":6}\n')