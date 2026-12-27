package app.sia.helper;

import android.os.Build;
import android.os.Looper;
import android.os.Process;
import android.system.Os;

import app.sia.helper.protocol.Protocol;
import app.sia.helper.session.SessionServer;

import java.io.File;
import java.lang.reflect.Field;

import javax.net.ssl.SSLServerSocket;

public final class Main {
    private Main() {}

    public static void main(String[] args) {
        int status = 0;
        try {
            run(args);
        } catch (Throwable t) {
            Ln.e("helper failed", t);
            status = 1;
        } finally {
            System.exit(status);
        }
    }

    private static void run(String[] args) throws Exception {
        dropRoot();
        HiddenApi.exemptAll();
        prepareMainLooper();
        Options options = Options.parse(args);
        Ln.init(new File(options.logFile));
        Ln.i("Sia helper " + Protocol.HELPER_VERSION + " uid=" + Process.myUid()
                + " sdk=" + Build.VERSION.SDK_INT
                + " " + Build.MANUFACTURER + " " + Build.MODEL);

        byte[] token = readAndDeleteToken(new File(options.tokenFile));
        Workarounds.apply();
        FakeContext.get();

        TlsMaterial tls = TlsMaterial.loadOrCreate(new File(options.tlsDir));
        SSLServerSocket socket = tls.bind(options.bind, options.port);
        SessionServer server = new SessionServer(socket, token);
        writePid(new File(options.pidFile));
        writeReady(options, server.port(), tls.certSha256Hex);

        Thread accept = new Thread(server::serve, "sia-accept");
        accept.start();
        Looper.loop();
        server.shutdown();
    }

    private static byte[] readAndDeleteToken(File file) throws Exception {
        if (!file.isFile()) {
            throw new IllegalStateException("token file missing");
        }
        byte[] token = Files.readAll(file);
        if (!file.delete()) {
            Ln.w("could not delete token file");
        }
        if (token.length != Protocol.TOKEN_LEN) {
            throw new IllegalStateException("token length " + token.length);
        }
        return token;
    }

    private static void writePid(File file) throws Exception {
        Files.writeUtf8(file, Integer.toString(Process.myPid()));
    }

    private static void writeReady(Options options, int port, String certSha256) throws Exception {
        String json = "{\n"
                + "  \"protocol\": 1,\n"
                + "  \"helper_version\": \"" + Protocol.HELPER_VERSION + "\",\n"
                + "  \"pid\": " + Process.myPid() + ",\n"
                + "  \"port\": " + port + ",\n"
                + "  \"cert_sha256\": \"" + certSha256 + "\",\n"
                + "  \"android_sdk\": " + Build.VERSION.SDK_INT + ",\n"
                + "  \"manufacturer\": \"" + jsonEscape(Build.MANUFACTURER) + "\",\n"
                + "  \"model\": \"" + jsonEscape(Build.MODEL) + "\"\n"
                + "}\n";
        Files.writeUtf8(new File(options.readyFile), json);
        Ln.i("ready port=" + port);
    }

    private static String jsonEscape(String s) {
        return s == null ? "" : s.replace("\\", "\\\\").replace("\"", "\\\"");
    }

    private static void dropRoot() {
        try {
            if (Os.getuid() == 0) {
                Os.setuid(2000);
            }
        } catch (Exception e) {
            Ln.w("cannot drop root: " + e.getMessage());
        }
    }

    private static void prepareMainLooper() {
        Looper.prepare();
        try {
            Field field = Looper.class.getDeclaredField("sMainLooper");
            field.setAccessible(true);
            field.set(null, Looper.myLooper());
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }
}
