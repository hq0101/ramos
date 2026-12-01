'use strict';
// Dependency-free, read-only preview of the design prototype.
const http=require('node:http');
const fs=require('node:fs');
const path=require('node:path');
const root=path.resolve(__dirname,'../docs/prototype');
const assets=new Map([['/','index.html'],['/index.html','index.html'],['/styles.css','styles.css'],['/app.js','app.js']]);
const types={'.html':'text/html; charset=utf-8','.css':'text/css; charset=utf-8','.js':'text/javascript; charset=utf-8'};
const port=Number(process.env.PORT||0);
if(!Number.isInteger(port)||port<0||port>65535)throw new Error('PORT must be between 0 and 65535');
const server=http.createServer((req,res)=>{
  if(!['GET','HEAD'].includes(req.method)){res.writeHead(405,{'Allow':'GET, HEAD'});res.end();return;}
  let pathname;try{pathname=new URL(req.url,'http://127.0.0.1').pathname;}catch{res.writeHead(400);res.end();return;}
  const filename=assets.get(pathname);
  if(!filename){res.writeHead(404);res.end('Not found');return;}
  fs.readFile(path.join(root,filename),(error,content)=>{
    if(error){res.writeHead(500);res.end('Could not read preview asset');return;}
    res.writeHead(200,{'Content-Type':types[path.extname(filename)],'Cache-Control':'no-store','X-Content-Type-Options':'nosniff'});
    res.end(req.method==='HEAD'?undefined:content);
  });
});
server.listen(port,'127.0.0.1',()=>process.stdout.write(`Ramos design preview: http://127.0.0.1:${server.address().port}\n`));
