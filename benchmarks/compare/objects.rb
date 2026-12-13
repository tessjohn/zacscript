class Point
  def initialize(x, y) = (@x = x; @y = y)
  def sum = @x + @y
end
t = 0
2000000.times { |i| p = Point.new(i, 1); t = t + p.sum }
puts t
