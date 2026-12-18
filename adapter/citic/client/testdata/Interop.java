import com.citicbank.baselib.crypto.algorithm.*;
import com.citicbank.baselib.crypto.util.CryptUtil;
import java.security.*;
import java.nio.file.*;
import java.util.*;
import cfca.sadk.algorithm.sm2.SM2PrivateKey;
public class Interop {
 static String b64(byte[] b){return Base64.getEncoder().encodeToString(b);}
 public static void main(String[] args)throws Exception{
  KeyPair pair=SM2.generateKeyPair();
  PrivateKey privateKey=pair.getPrivate();
  byte[] raw=((SM2PrivateKey)privateKey).getDByBytesWithPublicKey();
  byte[] plain="{\"message\":\"中信互通测试\",\"amount\":123}".getBytes("UTF-8");
  byte[] key="1234567890abcdef".getBytes("UTF-8");
  String publicKey=SM2.getPublicKey(pair);
  byte[] encrypted=SM4.encrypt(plain,key,"SM4/CBC/PKCS7Padding","0000000000000000".getBytes("UTF-8"));
  Map<String,String> f=new LinkedHashMap<>();
  f.put("private",b64(raw));f.put("public",publicKey);f.put("pkcs8",b64(privateKey.getEncoded()));
  f.put("private_short",b64(CryptUtil.encryptPrivateKey(privateKey,"111111".toCharArray())));
  f.put("private_long",b64(CryptUtil.encryptPrivateKey(privateKey,"12345678".toCharArray())));
  f.put("private_modern",b64(SM4.encrypt(raw,MessageDigest.getInstance("MD5").digest("123456".getBytes("UTF-8")),"SM4/CBC/PKCS7Padding",null)));
  f.put("plain",b64(plain));f.put("body",b64(encrypted));f.put("session_key",b64(SM2.encrypt(publicKey,key)));
  f.put("signature",b64(SM2.sign(privateKey,plain)));
  StringBuilder json=new StringBuilder("{\n");for(Map.Entry<String,String>e:f.entrySet()){json.append("  \"").append(e.getKey()).append("\":\"").append(e.getValue()).append("\",\n");}
  json.setLength(json.length()-2);json.append("\n}\n");Files.write(Paths.get(args[0]),json.toString().getBytes("UTF-8"));
  System.out.println("Java fixture generated: "+args[0]);
 }
}
