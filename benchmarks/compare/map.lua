local m = {}
for i = 0, 999999 do m[i + 0.5] = i * 2 end
local s = 0
for i = 0, 999999 do s = s + m[i + 0.5] end
print(string.format("%.0f", s))
