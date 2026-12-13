s = ""
for i in range(20000): s = s + "x"
xs = []
for i in range(20000): xs.append(s)
print(len(xs))
