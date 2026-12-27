package app.sia.helper;

import java.math.BigInteger;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.PrivateKey;
import java.security.PublicKey;
import java.security.Signature;
import java.security.cert.CertificateFactory;
import java.security.cert.X509Certificate;
import java.security.spec.ECGenParameterSpec;
import java.util.Calendar;
import java.util.Date;
import java.util.TimeZone;

/** Minimal P-256 self-signed certificate for the helper TLS listener. */
public final class SelfSignedCert {
    public final PrivateKey privateKey;
    public final X509Certificate certificate;
    public final byte[] certDer;

    private SelfSignedCert(PrivateKey privateKey, X509Certificate certificate, byte[] certDer) {
        this.privateKey = privateKey;
        this.certificate = certificate;
        this.certDer = certDer;
    }

    public static SelfSignedCert generate() throws Exception {
        KeyPairGenerator kpg = KeyPairGenerator.getInstance("EC");
        kpg.initialize(new ECGenParameterSpec("secp256r1"));
        KeyPair kp = kpg.generateKeyPair();
        byte[] tbs = tbsCertificate(kp.getPublic());
        Signature sig = Signature.getInstance("SHA256withECDSA");
        sig.initSign(kp.getPrivate());
        sig.update(tbs);
        byte[] signature = sig.sign();
        byte[] certDer = sequence(concat(tbs, algId(), bitString(signature)));
        CertificateFactory cf = CertificateFactory.getInstance("X.509");
        X509Certificate cert = (X509Certificate) cf.generateCertificate(new java.io.ByteArrayInputStream(certDer));
        cert.verify(kp.getPublic());
        return new SelfSignedCert(kp.getPrivate(), cert, certDer);
    }

    public static SelfSignedCert load(byte[] pkcs8, byte[] certDer) throws Exception {
        java.security.KeyFactory kf = java.security.KeyFactory.getInstance("EC");
        PrivateKey key = kf.generatePrivate(new java.security.spec.PKCS8EncodedKeySpec(pkcs8));
        CertificateFactory cf = CertificateFactory.getInstance("X.509");
        X509Certificate cert = (X509Certificate) cf.generateCertificate(new java.io.ByteArrayInputStream(certDer));
        cert.checkValidity();
        cert.verify(cert.getPublicKey());
        return new SelfSignedCert(key, cert, certDer);
    }

    private static byte[] tbsCertificate(PublicKey publicKey) {
        byte[] serial = integer(BigInteger.valueOf(System.currentTimeMillis()));
        byte[] alg = algId();
        byte[] issuer = nameCn("SiaHelper");
        byte[] validity = validity();
        byte[] subject = issuer;
        byte[] spki = publicKey.getEncoded();
        byte[] version = tagged(0, integer(BigInteger.valueOf(2))); // v3
        return sequence(concat(version, serial, alg, issuer, validity, subject, spki));
    }

    private static byte[] algId() {
        // ecdsa-with-SHA256 1.2.840.10045.4.3.2
        byte[] oid = oid(new int[] {1, 2, 840, 10045, 4, 3, 2});
        return sequence(oid);
    }

    private static byte[] nameCn(String cn) {
        byte[] oid = oid(new int[] {2, 5, 4, 3});
        byte[] value = tlv(0x0c, cn.getBytes(java.nio.charset.StandardCharsets.UTF_8));
        byte[] atv = sequence(concat(oid, value));
        byte[] rdn = tlv(0x31, atv);
        return sequence(rdn);
    }

    private static byte[] validity() {
        Calendar cal = Calendar.getInstance(TimeZone.getTimeZone("UTC"));
        Date notBefore = cal.getTime();
        cal.add(Calendar.YEAR, 10);
        Date notAfter = cal.getTime();
        return sequence(concat(utcTime(notBefore), utcTime(notAfter)));
    }

    private static byte[] utcTime(Date date) {
        Calendar cal = Calendar.getInstance(TimeZone.getTimeZone("UTC"));
        cal.setTime(date);
        String s = String.format(
                java.util.Locale.US,
                "%02d%02d%02d%02d%02d%02dZ",
                cal.get(Calendar.YEAR) % 100,
                cal.get(Calendar.MONTH) + 1,
                cal.get(Calendar.DAY_OF_MONTH),
                cal.get(Calendar.HOUR_OF_DAY),
                cal.get(Calendar.MINUTE),
                cal.get(Calendar.SECOND));
        return tlv(0x17, s.getBytes(java.nio.charset.StandardCharsets.US_ASCII));
    }

    private static byte[] integer(BigInteger v) {
        byte[] raw = v.toByteArray();
        return tlv(0x02, raw);
    }

    private static byte[] bitString(byte[] data) {
        byte[] body = new byte[data.length + 1];
        System.arraycopy(data, 0, body, 1, data.length);
        return tlv(0x03, body);
    }

    private static byte[] tagged(int n, byte[] inner) {
        return tlv(0xa0 | n, inner);
    }

    private static byte[] sequence(byte[] body) {
        return tlv(0x30, body);
    }

    private static byte[] oid(int[] parts) {
        java.io.ByteArrayOutputStream out = new java.io.ByteArrayOutputStream();
        out.write(parts[0] * 40 + parts[1]);
        for (int i = 2; i < parts.length; i++) {
            writeBase128(out, parts[i]);
        }
        return tlv(0x06, out.toByteArray());
    }

    private static void writeBase128(java.io.ByteArrayOutputStream out, int value) {
        int tmp = value;
        int n = 0;
        do {
            n++;
            tmp >>= 7;
        } while (tmp > 0);
        for (int i = n - 1; i >= 0; i--) {
            int b = (value >> (i * 7)) & 0x7f;
            if (i != 0) {
                b |= 0x80;
            }
            out.write(b);
        }
    }

    private static byte[] tlv(int tag, byte[] value) {
        java.io.ByteArrayOutputStream out = new java.io.ByteArrayOutputStream();
        out.write(tag);
        writeLen(out, value.length);
        out.write(value, 0, value.length);
        return out.toByteArray();
    }

    private static void writeLen(java.io.ByteArrayOutputStream out, int len) {
        if (len < 128) {
            out.write(len);
            return;
        }
        if (len < 256) {
            out.write(0x81);
            out.write(len);
            return;
        }
        out.write(0x82);
        out.write((len >>> 8) & 0xff);
        out.write(len & 0xff);
    }

    private static byte[] concat(byte[]... parts) {
        int n = 0;
        for (byte[] p : parts) {
            n += p.length;
        }
        byte[] out = new byte[n];
        int off = 0;
        for (byte[] p : parts) {
            System.arraycopy(p, 0, out, off, p.length);
            off += p.length;
        }
        return out;
    }
}
