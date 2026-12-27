import app.sia.helper.protocol.Frame;
import app.sia.helper.protocol.Messages;
import app.sia.helper.protocol.Protocol;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.Signature;
import java.security.cert.CertificateFactory;
import java.security.cert.X509Certificate;
import java.security.spec.ECGenParameterSpec;
import java.util.Collections;

/** Desktop smoke test for SIA1 framing. Android helper classes are not loaded. */
public final class HostSelfTest {
    public static void main(String[] args) throws Exception {
        byte[] token = new byte[32];
        for (int i = 0; i < token.length; i++) {
            token[i] = (byte) i;
        }
        byte[] hello = Messages.hello(1, 1, token, "SiaMac", Protocol.CAP_CLIENT_HEVC);
        Messages.Hello parsed = Messages.parseHello(hello);
        if (!"SiaMac".equals(parsed.clientName) || parsed.token[3] != 3) {
            throw new AssertionError("HELLO roundtrip");
        }

        Messages.OpenSession open = new Messages.OpenSession();
        open.width = 1280;
        open.height = 800;
        open.dpi = 240;
        open.codecPref = 1;
        open.videoBitrate = 8_000_000;
        open.maxFps = 60;
        open.flags = Protocol.OPEN_START_APP;
        open.imePolicy = 255;
        open.packageName = "com.android.settings";
        Messages.OpenSession parsedOpen = Messages.parseOpenSession(Messages.openSession(open));
        if (!"com.android.settings".equals(parsedOpen.packageName) || parsedOpen.width != 1280) {
            throw new AssertionError("OPEN_SESSION roundtrip");
        }

        Messages.AppEntry app = new Messages.AppEntry();
        app.packageName = "com.android.settings";
        app.label = "Settings";
        app.system = true;
        if (Messages.parseAppList(Messages.appList(Collections.singletonList(app))).size() != 1) {
            throw new AssertionError("APP_LIST roundtrip");
        }

        byte[] sps = new byte[] {0, 0, 0, 1, 0x67, 0x42};
        byte[] video = Messages.videoConfig(1, 800, 480, 240, 0, 8_000_000, sps);
        int configLen = ((video[12] & 0xff) << 8) | (video[13] & 0xff);
        if (video.length != 14 + sps.length || configLen != sps.length || video[14] != 0 || video[18] != 0x67) {
            throw new AssertionError("VIDEO_CONFIG layout");
        }

        Frame frame = new Frame(Protocol.TYPE_HELLO, 0, 0, 1, hello);
        ByteArrayOutputStream buf = new ByteArrayOutputStream();
        frame.write(buf);
        Frame back = Frame.read(new ByteArrayInputStream(buf.toByteArray()));
        if (back.type != Protocol.TYPE_HELLO || back.seq != 1 || back.payload.length != hello.length) {
            throw new AssertionError("frame roundtrip");
        }

        KeyPairGenerator kpg = KeyPairGenerator.getInstance("EC");
        kpg.initialize(new ECGenParameterSpec("secp256r1"));
        KeyPair kp = kpg.generateKeyPair();
        Signature sig = Signature.getInstance("SHA256withECDSA");
        sig.initSign(kp.getPrivate());
        sig.update(new byte[] {1, 2, 3});
        byte[] signed = sig.sign();
        sig.initVerify(kp.getPublic());
        sig.update(new byte[] {1, 2, 3});
        if (!sig.verify(signed)) {
            throw new AssertionError("ecdsa");
        }
        CertificateFactory.getInstance("X.509");
        System.out.println("host selftest ok");
    }
}
