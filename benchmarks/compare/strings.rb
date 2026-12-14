s = +""
20000.times { s = s + "x" }
xs = []
20000.times { xs << s }
raise "incorrect concatenation" unless xs.last == "x" * 20000
puts xs.length
