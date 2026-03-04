#/bin/sh

#openssl pkcs12 -in cert7788.pfx -nocerts -out cert.key -passin 'pass:7788' -passout 'pass:7788' -legacy
#openssl pkcs12 -in cert7788.pfx -clcerts -nokeys -out 7788.crt -passin 'pass:7788' -legacy
#openssl pkcs12 -export -out 7788.p12 -inkey cert.key -in 7788.crt -passin 'pass:7788' -passout 'pass:7788' -legacy
#xmlsec1 --sign --dtd-file assets/sign-documento.dtd --output xml_signed.xml --pkcs12 7788.p12 --pwd 7788 --node-xpath /DTE dte.xml


openssl pkcs12 -in cert7788.pfx -out temp.pem -nodes -passin 'pass:7788' -legacy && openssl pkcs12 -export -in temp.pem -out 7788_modern.p12 -passout 'pass:7788'
openssl pkcs12 -in 7788_modern.p12 -nocerts -out cert.key -passin 'pass:7788' -passout 'pass:7788'
openssl pkcs12 -in 7788_modern.p12 -clcerts -nokeys -out 7788.crt -passin 'pass:7788'


xmlsec1 --sign \
  --pkcs12 7788_modern.p12 --pwd 7788 \
  --id-attr:ID Documento \
  --node-xpath "/*[local-name()='DTE']/*[local-name()='Signature']" \
  --output xml_signed.xml dte.xml
