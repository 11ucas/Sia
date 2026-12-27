package app.sia.helper;

import android.system.Os;

import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;

public final class Files {
    private Files() {}

    public static byte[] readAll(File file) throws IOException {
        try (FileInputStream in = new FileInputStream(file)) {
            byte[] buf = new byte[(int) file.length()];
            int off = 0;
            while (off < buf.length) {
                int n = in.read(buf, off, buf.length - off);
                if (n < 0) {
                    break;
                }
                off += n;
            }
            if (off == buf.length) {
                return buf;
            }
            byte[] slim = new byte[off];
            System.arraycopy(buf, 0, slim, 0, off);
            return slim;
        }
    }

    public static void writeAll(File file, byte[] data) throws IOException {
        File parent = file.getParentFile();
        if (parent != null && !parent.exists() && !parent.mkdirs()) {
            throw new IOException("mkdirs failed: " + parent);
        }
        try (FileOutputStream out = new FileOutputStream(file)) {
            out.write(data);
        }
        chmod600(file);
    }

    public static void writeUtf8(File file, String text) throws IOException {
        writeAll(file, text.getBytes(StandardCharsets.UTF_8));
    }

    public static void chmod600(File file) {
        try {
            Os.chmod(file.getAbsolutePath(), 0600);
        } catch (Exception e) {
            Ln.w("chmod 0600 failed for " + file + ": " + e.getMessage());
        }
    }

    public static void chmod700(File dir) {
        try {
            Os.chmod(dir.getAbsolutePath(), 0700);
        } catch (Exception e) {
            Ln.w("chmod 0700 failed for " + dir + ": " + e.getMessage());
        }
    }
}
