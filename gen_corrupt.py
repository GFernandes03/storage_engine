with open("c1.jsonl", "w", encoding="utf-8", newline="\n") as f:
    f.write('{"id":1,"op":"put","key":1,"value":"hello"}\n')
    f.write('{"id":2,"op":"put","key":2,"value":"world"}\n')
with open("vv.jsonl", "w", encoding="utf-8", newline="\n") as f:
    f.write('{"id":3,"op":"verify"}\n')