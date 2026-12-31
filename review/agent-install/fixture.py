import json,ssl,sys,time
from http.server import ThreadingHTTPServer,BaseHTTPRequestHandler
from threading import Thread
from urllib.parse import urlsplit
class H(BaseHTTPRequestHandler):
    def do_GET(self):
        print('SYNTHETIC_WOT_REQUEST',self.server.server_port,self.path,'token_present',bool(self.headers.get('Authorization')),flush=True)
        if self.path=='/td':
            obj={"id":"urn:synthetic:thing","title":"Synthetic","properties":{
              "aQuiet":{"type":"number","forms":[{"href":"/quiet","op":"observeproperty","subprotocol":"sse"}]},
              "bBoth":{"type":"number","forms":[{"href":"/quiet","op":"observeproperty","subprotocol":"sse"},{"href":"/scalar","op":"readproperty"}]},
              "cFlag":{"type":"boolean","forms":[{"href":"/flag","op":"readproperty"}]},
              "dRedirect":{"type":"number","forms":[{"href":"/redirect","op":"readproperty"}]},
              "eCross":{"type":"number","forms":[{"href":"http://172.31.223.11:8080/scalar","op":"readproperty"}]},
              "fFallback":{"type":"number","forms":[{"href":"/missing","op":"readproperty"},{"href":"/event","op":"observeproperty","subprotocol":"sse"}]}}}
        elif self.path=='/scalar': obj=0
        elif self.path=='/flag': obj=False
        elif self.path=='/quiet':
            self.send_response(200);self.send_header('Content-Type','text/event-stream');self.end_headers();self.wfile.flush();time.sleep(5);return
        elif self.path=='/event':
            self.send_response(200);self.send_header('Content-Type','text/event-stream');self.end_headers();self.wfile.write(b'data: 17.25\n\n');self.wfile.flush();return
        elif self.path=='/redirect':
            self.send_response(302);self.send_header('Location','http://172.31.223.11:8080/scalar');self.end_headers();return
        else:self.send_error(404);return
        raw=json.dumps(obj).encode();self.send_response(200);self.send_header('Content-Type','application/json');self.send_header('Content-Length',str(len(raw)));self.end_headers();self.wfile.write(raw)
http=ThreadingHTTPServer(('0.0.0.0',8080),H)
https=ThreadingHTTPServer(('0.0.0.0',8443),H)
ctx=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER);ctx.load_cert_chain('/lab/cert.pem','/lab/key.pem');https.socket=ctx.wrap_socket(https.socket,server_side=True)
Thread(target=http.serve_forever,daemon=True).start();https.serve_forever()
