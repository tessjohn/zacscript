local Point = {}; Point.__index = Point
function Point.new(x, y) return setmetatable({x = x, y = y}, Point) end
function Point:sum() return self.x + self.y end
local t = 0
for i = 0, 1999999 do local p = Point.new(i, 1); t = t + p:sum() end
print(string.format("%.0f", t))
