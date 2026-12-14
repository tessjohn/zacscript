s = ""
for i in range(20000): s = s + "x"
xs = []
for i in range(20000): xs.append(s)
if xs[-1] != "x" * 20000:
    raise ValueError("incorrect concatenation")
print(len(xs))
