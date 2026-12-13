m = {}
1000000.times { |i| m[i] = i * 2 }
s = 0
1000000.times { |i| s = s + m[i] }
puts s
