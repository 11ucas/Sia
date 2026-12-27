package app.sia.helper;

import android.util.Log;

import java.io.File;
import java.io.FileOutputStream;
import java.io.PrintWriter;
import java.io.StringWriter;
import java.nio.charset.StandardCharsets;
import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.Locale;

public final class Ln {
    private static final String TAG = "SiaHelper";
    private static File logFile;

    private Ln() {}

    public static void init(File file) {
        logFile = file;
    }

    public static void i(String msg) {
        write("I", msg, null);
    }

    public static void w(String msg) {
        write("W", msg, null);
    }

    public static void w(String msg, Throwable t) {
        write("W", msg, t);
    }

    public static void e(String msg) {
        write("E", msg, null);
    }

    public static void e(String msg, Throwable t) {
        write("E", msg, t);
    }

    private static synchronized void write(String level, String msg, Throwable t) {
        String line = stamp() + " " + level + " " + msg;
        if (t != null) {
            StringWriter sw = new StringWriter();
            t.printStackTrace(new PrintWriter(sw));
            line = line + "\n" + sw;
        }
        if ("E".equals(level)) {
            Log.e(TAG, msg, t);
            System.err.println(line);
        } else {
            Log.i(TAG, msg);
            System.out.println(line);
        }
        if (logFile != null) {
            try (FileOutputStream out = new FileOutputStream(logFile, true)) {
                out.write((line + "\n").getBytes(StandardCharsets.UTF_8));
            } catch (Exception ignored) {
                // logging must not crash the helper
            }
        }
    }

    private static String stamp() {
        return new SimpleDateFormat("yyyy-MM-dd HH:mm:ss.SSS", Locale.US).format(new Date());
    }
}
