public class Steady {
    static double run(double n) { double total = 0, i = 0; while (i < n) { total = total + i; i = i + 1; } return total; }
    public static void main(String[] a) {
        String mode = a.length > 0 ? a[0] : "jit";
        for (int r = 1; r <= 5; r++) {
            long s = System.nanoTime();
            double t = run(20_000_000);
            long e = System.nanoTime();
            System.out.printf("%s run %d: %.2f ns/iteration (%.0f)%n", mode, r, (e - s) / 2e7, t);
        }
    }
}
