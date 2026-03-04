import express, { Request, Response } from 'express';
import morgan from 'morgan';
import * as grpc from '@grpc/grpc-js';
import { connect, Contract, hash, Identity, Signer, signers } from '@hyperledger/fabric-gateway';
import * as crypto from 'crypto';
import { promises as fs } from 'fs';
import * as path from 'path';

const channelName = envOrDefault('CHANNEL_NAME', 'mychannel');
const chaincodeName = envOrDefault('CHAINCODE_NAME', 'degreecc');
const mspId = envOrDefault('MSP_ID', 'Org1MSP'); // HES org

// HES crypto material (Org1 admin or app user)
const cryptoPath = envOrDefault(
  'CRYPTO_PATH',
  path.resolve(__dirname, '..', '..', 'test-network', 'organizations', 'peerOrganizations', 'org1.example.com'),
);

const keyDirectoryPath = envOrDefault(
  'KEY_DIRECTORY_PATH',
  path.resolve(cryptoPath, 'users', 'User1@org1.example.com', 'msp', 'keystore'),
);

const certDirectoryPath = envOrDefault(
  'CERT_DIRECTORY_PATH',
  path.resolve(cryptoPath, 'users', 'User1@org1.example.com', 'msp', 'signcerts'),
);

const tlsCertPath = envOrDefault(
  'TLS_CERT_PATH',
  path.resolve(cryptoPath, 'peers', 'peer0.org1.example.com', 'tls', 'ca.crt'),
);

const peerEndpoint = envOrDefault('PEER_ENDPOINT', 'localhost:7051');
const peerHostAlias = envOrDefault('PEER_HOST_ALIAS', 'peer0.org1.example.com');

let contractPromise: Promise<Contract> | undefined;

async function getContract(): Promise<Contract> {
  if (!contractPromise) {
    contractPromise = (async () => {
      const client = await newGrpcConnection();
      const gateway = connect({
        client,
        identity: await newIdentity(),
        signer: await newSigner(),
        hash: hash.sha256,
      });
      const network = gateway.getNetwork(channelName);
      return network.getContract(chaincodeName);
    })();
  }
  return contractPromise;
}

const app = express();
app.use(express.json());
app.use(morgan('dev'));

// Submit degree (user via HES portal)
app.post('/degrees', async (req: Request, res: Response) => {
  try {
    const { degreeId, userKey, universityId, program, year, docsHash } = req.body;
    const contract = await getContract();
    await contract.submitTransaction(
      'SubmitDegree',
      String(degreeId),
      String(userKey),
      String(universityId),
      String(program),
      String(year),
      String(docsHash),
    );
    res.status(201).json({ degreeId, status: 'SUBMITTED' });
  } catch (err) {
    console.error(err);
    res.status(500).json({ error: String(err) });
  }
});

// University confirm/reject degree
app.post('/degrees/:id/university-confirm', async (req: Request, res: Response) => {
  try {
    const approve = Boolean(req.body.approve);
    const degreeId = req.params.id;
    const contract = await getContract();
    await contract.submitTransaction('UniversityConfirm', degreeId, approve ? 'true' : 'false');
    res.json({ degreeId, approve });
  } catch (err) {
    console.error(err);
    res.status(500).json({ error: String(err) });
  }
});

// HES marks verified
app.post('/degrees/:id/hes-verify', async (req: Request, res: Response) => {
  try {
    const degreeId = req.params.id;
    const contract = await getContract();
    await contract.submitTransaction('HESMarkVerified', degreeId);
    res.json({ degreeId, status: 'HES_VERIFIED' });
  } catch (err) {
    console.error(err);
    res.status(500).json({ error: String(err) });
  }
});

// Employer lookup by userKey
app.get('/degrees', async (req: Request, res: Response) => {
  try {
    const userKey = String(req.query.userKey || '');
    const contract = await getContract();
    const resultBytes = await contract.evaluateTransaction('GetDegreesByUserKey', userKey);
    const json = resultBytes.toString();
    res.json(JSON.parse(json));
  } catch (err) {
    console.error(err);
    res.status(500).json({ error: String(err) });
  }
});

const port = Number(process.env.PORT || 3000);
app.listen(port, () => {
  console.log(`Degree verification API listening on http://localhost:${port}`);
});

async function newGrpcConnection(): Promise<grpc.Client> {
  const tlsRootCert = await fs.readFile(tlsCertPath);
  const tlsCredentials = grpc.credentials.createSsl(tlsRootCert);
  return new grpc.Client(peerEndpoint, tlsCredentials, {
    'grpc.ssl_target_name_override': peerHostAlias,
  });
}

async function newIdentity(): Promise<Identity> {
  const certPath = await getFirstDirFileName(certDirectoryPath);
  const credentials = await fs.readFile(certPath);
  return { mspId, credentials };
}

async function newSigner(): Promise<Signer> {
  const keyPath = await getFirstDirFileName(keyDirectoryPath);
  const privateKeyPem = await fs.readFile(keyPath);
  const privateKey = crypto.createPrivateKey(privateKeyPem);
  return signers.newPrivateKeySigner(privateKey);
}

async function getFirstDirFileName(dirPath: string): Promise<string> {
  const files = await fs.readdir(dirPath);
  const file = files[0];
  if (!file) {
    throw new Error(`No files in directory: ${dirPath}`);
  }
  return path.join(dirPath, file);
}

function envOrDefault(key: string, defaultValue: string): string {
  return process.env[key] || defaultValue;
}

