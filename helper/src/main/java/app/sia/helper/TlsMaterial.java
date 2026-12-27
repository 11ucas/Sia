package app.sia.helper;

import java.io.File;
import java.security.KeyStore;
import java.security.MessageDigest;
import java.security.cert.Certificate;

import javax.net.ssl.KeyManagerFactory;
import javax.net.ssl.SSLContext;
import javax.net.ssl.SSLServerSocket;
import javax.net.ssl.SSLServerSocketFactory;

public final class TlsMaterial {
    public final SSLContext sslContext;
    public final String certSha256Hex;

    private TlsMaterial(SSLContext sslContext, String certSha256Hex) {
        this.sslContext = sslContext;
        this.certSha256Hex = certSha256Hex;
    }

    public static TlsMaterial loadOrCreate(File dir) throws Exception {
        if (!dir.exists() && !dir.mkdirs()) {
            throw new IllegalStateException("cannot create " + dir);
        }
        Files.chmod700(dir);
        File keyFile = new File(dir, "key.pk8");
        File certFile = new File(dir, "cert.der");
        SelfSignedCert material;
        if (keyFile.isFile() && certFile.isFile()) {
            try {
                material = SelfSignedCert.load(Files.readAll(keyFile), Files.readAll(certFile));
            } catch (Exception e) {
                Ln.w("TLS material damaged, regenerating: " + e.getMessage());
                material = SelfSignedCert.generate();
                persist(keyFile, certFile, material);
            }
        } else {
            material = SelfSignedCert.generate();
            persist(keyFile, certFile, material);
        }

        KeyStore ks = KeyStore.getInstance(KeyStore.getDefaultType());
        ks.load(null);
        ks.setKeyEntry("sia", material.privateKey, new char[0], new Certificate[] {material.certificate});
        KeyManagerFactory kmf = KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm());
        kmf.init(ks, new char[0]);
        SSLContext ctx = SSLContext.getInstance("TLSv1.3");
        ctx.init(kmf.getKeyManagers(), null, null);

        MessageDigest sha = MessageDigest.getInstance("SHA-256");
        String hex = toHex(sha.digest(material.certDer));
        return new TlsMaterial(ctx, hex);
    }

    public SSLServerSocket bind(String host, int port) throws Exception {
        SSLServerSocketFactory factory = sslContext.getServerSocketFactory();
        SSLServerSocket socket = (SSLServerSocket) factory.createServerSocket();
        socket.setReuseAddress(true);
        socket.setEnabledProtocols(new String[] {"TLSv1.3"});
        socket.bind(new java.net.InetSocketAddress(host, port));
        return socket;
    }

    private static void persist(File keyFile, File certFile, SelfSignedCert material) throws Exception {
        Files.writeAll(keyFile, material.privateKey.getEncoded());
        Files.writeAll(certFile, material.certDer);
    }

    public static String toHex(byte[] data) {
        StringBuilder sb = new StringBuilder(data.length * 2);
        for (byte b : data) {
            sb.append(String.format("%02x", b & 0xff));
        }
        return sb.toString();
    }
}
