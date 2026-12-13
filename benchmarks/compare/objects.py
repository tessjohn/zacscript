class Point:
    def __init__(self, x, y): self.x = x; self.y = y
    def sum(self): return self.x + self.y
t = 0
for i in range(2000000):
    p = Point(i, 1); t = t + p.sum()
print(t)
