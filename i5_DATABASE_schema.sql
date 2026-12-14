--
-- PostgreSQL database dump
--

-- Dumped from database version 9.5.3
-- Dumped by pg_dump version 9.5.3

SET statement_timeout = 0;
SET lock_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SET check_function_bodies = false;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: plpgsql; Type: EXTENSION; Schema: -; Owner: 
--

CREATE EXTENSION IF NOT EXISTS plpgsql WITH SCHEMA pg_catalog;


--
-- Name: EXTENSION plpgsql; Type: COMMENT; Schema: -; Owner: 
--

COMMENT ON EXTENSION plpgsql IS 'PL/pgSQL procedural language';


SET search_path = public, pg_catalog;

--
-- Name: acc_genrep_aruskas(timestamp without time zone, timestamp without time zone, timestamp without time zone, timestamp without time zone, character varying, character varying, character varying, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION acc_genrep_aruskas(saawal timestamp without time zone, saakhir timestamp without time zone, pawal timestamp without time zone, pakhir timestamp without time zone, user_gen character varying, pmatauang character varying, pkodeacc character varying, prate numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$


 
  DECLARE cnt INT; 
  DECLARE lastNum INT; 
  DECLARE lastNumKT INT; 
  
  DECLARE dDebet NUMERIC; 
  DECLARE dKredit NUMERIC; 
	DECLARE dNilaiKas NUMERIC;
  DECLARE sPosisi VARCHAR(50);
  DECLARE sKtKas VARCHAR(100);
  DECLARE sNamaKt VARCHAR(100);
  DECLARE sGrupAktv VARCHAR(100);
  
  DECLARE dTotalIN NUMERIC;
  DECLARE dTotalOUT NUMERIC;
  DECLARE dTotalNoKT NUMERIC;
  DECLARE dTotalSA NUMERIC;
  DECLARE dTotal NUMERIC;
  DECLARE dSelisihKas NUMERIC;
  DECLARE sKasSelisihKet VARCHAR(100);  		


	-- OPERASIONAL --
	DECLARE curKategoriKasAktivitasOPR CURSOR FOR 				
					SELECT tbl_tmp.grupaktivitas, tbl_tmp.namakategori, SUM(tbl_tmp.debet) as debet, SUM(tbl_tmp.kredit) as kredit, SUM(tbl_tmp.debet) -SUM(tbl_tmp.kredit) as Kas FROM (
					SELECT  tbl_kategori_kas.grupaktivitas, tbl_kategori_kas.namakategori, tbl_accjurnal.notransaksi, tbl_accjurnal.kodeacc, tbl_perkiraan.namaacc,
					tbl_accjurnal.tanggal, tbl_accjurnal.keterangan, tbl_accjurnal.matauang, 
					tbl_perkiraan.matauang AS muacc,tbl_accjurnal.rate, tbl_matauang.tipe, 
					acc_posisi_debet(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rdebet, 
					acc_posisi_kredit(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rkredit, 
					tbl_accjurnal.debet,tbl_accjurnal.kredit,tbl_perkiraan.kelompok 
					FROM tbl_accjurnal 
					INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc) 
					INNER JOIN tbl_matauang ON (tbl_accjurnal.matauang = tbl_matauang.matauang) 
					LEFT JOIN tbl_kategori_kas ON (tbl_accjurnal.kategori_kas = tbl_kategori_kas.kodekategori) 
					WHERE (tbl_accjurnal.tanggal BETWEEN pawal AND pakhir) AND (tbl_accjurnal.kodeacc = pkodeacc) AND tbl_kategori_kas.grupaktivitas = 'Operasional'
					ORDER BY tbl_accjurnal.kodeacc, tbl_accjurnal.tanggal 
					) AS tbl_tmp GROUP BY tbl_tmp.grupaktivitas, tbl_tmp.namakategori;				
					
	-- INVESTASI --				
	DECLARE curKategoriKasAktivitasINV CURSOR FOR 				
					SELECT tbl_tmp.grupaktivitas, tbl_tmp.namakategori, SUM(tbl_tmp.debet) as debet, SUM(tbl_tmp.kredit) as kredit, SUM(tbl_tmp.debet) -SUM(tbl_tmp.kredit) as Kas FROM (
					SELECT  tbl_kategori_kas.grupaktivitas, tbl_kategori_kas.namakategori, tbl_accjurnal.notransaksi, tbl_accjurnal.kodeacc, tbl_perkiraan.namaacc,
					tbl_accjurnal.tanggal, tbl_accjurnal.keterangan, tbl_accjurnal.matauang, 
					tbl_perkiraan.matauang AS muacc,tbl_accjurnal.rate, tbl_matauang.tipe, 
					acc_posisi_debet(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rdebet, 
					acc_posisi_kredit(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rkredit, 
					tbl_accjurnal.debet,tbl_accjurnal.kredit,tbl_perkiraan.kelompok 
					FROM tbl_accjurnal 
					INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc) 
					INNER JOIN tbl_matauang ON (tbl_accjurnal.matauang = tbl_matauang.matauang) 
					LEFT JOIN tbl_kategori_kas ON (tbl_accjurnal.kategori_kas = tbl_kategori_kas.kodekategori) 
					WHERE (tbl_accjurnal.tanggal BETWEEN pawal AND pakhir) AND (tbl_accjurnal.kodeacc = pkodeacc) AND tbl_kategori_kas.grupaktivitas = 'Investasi' 
					ORDER BY tbl_accjurnal.kodeacc, tbl_accjurnal.tanggal 
					) AS tbl_tmp GROUP BY tbl_tmp.grupaktivitas, tbl_tmp.namakategori;				
					
	
	-- PENDANAAN --				
	DECLARE curKategoriKasAktivitasDNA CURSOR FOR 				
					SELECT tbl_tmp.grupaktivitas, tbl_tmp.namakategori, SUM(tbl_tmp.debet) as debet, SUM(tbl_tmp.kredit) as kredit, SUM(tbl_tmp.debet) -SUM(tbl_tmp.kredit) as Kas FROM (
					SELECT  tbl_kategori_kas.grupaktivitas, tbl_kategori_kas.namakategori, tbl_accjurnal.notransaksi, tbl_accjurnal.kodeacc, tbl_perkiraan.namaacc,
					tbl_accjurnal.tanggal, tbl_accjurnal.keterangan, tbl_accjurnal.matauang, 
					tbl_perkiraan.matauang AS muacc,tbl_accjurnal.rate, tbl_matauang.tipe, 
					acc_posisi_debet(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rdebet, 
					acc_posisi_kredit(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rkredit, 
					tbl_accjurnal.debet,tbl_accjurnal.kredit,tbl_perkiraan.kelompok 
					FROM tbl_accjurnal 
					INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc) 
					INNER JOIN tbl_matauang ON (tbl_accjurnal.matauang = tbl_matauang.matauang) 
					LEFT JOIN tbl_kategori_kas ON (tbl_accjurnal.kategori_kas = tbl_kategori_kas.kodekategori) 
					WHERE (tbl_accjurnal.tanggal BETWEEN pawal AND pakhir) AND (tbl_accjurnal.kodeacc = pkodeacc) AND tbl_kategori_kas.grupaktivitas = 'Pendanaan' 
					ORDER BY tbl_accjurnal.kodeacc, tbl_accjurnal.tanggal 
					) AS tbl_tmp GROUP BY tbl_tmp.grupaktivitas, tbl_tmp.namakategori;							
				
				
	-- TANPA KATEGORI --				
	DECLARE curKategoriKasAktivitasTK CURSOR FOR 				
					SELECT tbl_tmp.grupaktivitas, tbl_tmp.namakategori, SUM(tbl_tmp.debet) as debet, SUM(tbl_tmp.kredit) as kredit, SUM(tbl_tmp.debet) -SUM(tbl_tmp.kredit) as Kas FROM (
					SELECT  tbl_kategori_kas.grupaktivitas, tbl_kategori_kas.namakategori, tbl_accjurnal.notransaksi, tbl_accjurnal.kodeacc, tbl_perkiraan.namaacc,
					tbl_accjurnal.tanggal, tbl_accjurnal.keterangan, tbl_accjurnal.matauang, 
					tbl_perkiraan.matauang AS muacc,tbl_accjurnal.rate, tbl_matauang.tipe, 
					acc_posisi_debet(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rdebet, 
					acc_posisi_kredit(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rkredit, 
					tbl_accjurnal.debet,tbl_accjurnal.kredit,tbl_perkiraan.kelompok 
					FROM tbl_accjurnal 
					INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc) 
					INNER JOIN tbl_matauang ON (tbl_accjurnal.matauang = tbl_matauang.matauang) 
					LEFT JOIN tbl_kategori_kas ON (tbl_accjurnal.kategori_kas = tbl_kategori_kas.kodekategori) 
					WHERE (tbl_accjurnal.tanggal BETWEEN pawal AND pakhir) AND (tbl_accjurnal.kodeacc = pkodeacc) AND tbl_kategori_kas.grupaktivitas IS NULL 
					ORDER BY tbl_accjurnal.kodeacc, tbl_accjurnal.tanggal 
					) AS tbl_tmp GROUP BY tbl_tmp.grupaktivitas, tbl_tmp.namakategori;			
	
	-- SALDO AWAL --						
	DECLARE curKategoriKasSA CURSOR FOR 
					SELECT SUM(tbl_tmp.debet) as debet, SUM(tbl_tmp.kredit) as kredit, SUM(tbl_tmp.debet)-SUM(tbl_tmp.kredit) as saldoawal FROM (

										 SELECT kodeacc, namaacc, kelompok, matauang, rate, sum(rdebet) as rdebet, sum(rkredit) as rkredit, 
                     sum(debet) as debet, sum(kredit) AS kredit FROM ( 
                     SELECT tbl_acc_sa.kodeacc, tbl_perkiraan.kelompok, tbl_perkiraan.namaacc, 
                     tbl_acc_sa.matauang, tbl_acc_sa.rate, acc_posisi_nc_debet(tbl_acc_sa.jumlah, tbl_perkiraan.kelompok) as rdebet, 
                     acc_posisi_nc_kredit(tbl_acc_sa.jumlah, tbl_perkiraan.kelompok) as rkredit, 
                     acc_posisi_nc_debet(hitungrate(tbl_acc_sa.matauang, tbl_acc_sa.rate, tbl_acc_sa.jumlah, 3),tbl_perkiraan.kelompok) AS debet, 
                     acc_posisi_nc_kredit(hitungrate(tbl_acc_sa.matauang, tbl_acc_sa.rate, tbl_acc_sa.jumlah, 3),tbl_perkiraan.kelompok) AS kredit 
                     FROM tbl_acc_sa 
                     INNER JOIN tbl_perkiraan ON (tbl_acc_sa.kodeacc = tbl_perkiraan.kodeacc) 
                     WHERE tbl_acc_sa.tanggal BETWEEN saawal AND pakhir AND (tbl_acc_sa.kodeacc = pkodeacc) 
                     UNION ALL 
                     SELECT tbl_accjurnal.kodeacc, tbl_perkiraan.kelompok, tbl_perkiraan.namaacc, tbl_accjurnal.matauang, 
                     tbl_accjurnal.rate, acc_posisi_debet(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) as rdebet, 
                     acc_posisi_kredit(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) as rkredit, 
                     tbl_accjurnal.debet, tbl_accjurnal.kredit 
                     FROM tbl_accjurnal 
                     INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc) 
                     WHERE (tbl_accjurnal.tanggal BETWEEN saawal AND saakhir) AND (tbl_accjurnal.kodeacc = pkodeacc) 
                     AND (tbl_perkiraan.kelompok IN ('1','2','3')) 
                     ) 
                     As TmpSA  
                     GROUP BY kodeacc, namaacc, kelompok, matauang, rate 	
                     HAVING abs(sum(debet)-sum(kredit)) > 0
										 
					) AS tbl_tmp;			
		

	-- OPERASIONAL ALL --
	DECLARE curKategoriKasAktivitasOPR_Semua CURSOR FOR 				
					SELECT tbl_tmp.grupaktivitas, tbl_tmp.namakategori, SUM(tbl_tmp.debet) as debet, SUM(tbl_tmp.kredit) as kredit, SUM(tbl_tmp.debet) -SUM(tbl_tmp.kredit) as Kas FROM (
					SELECT  tbl_kategori_kas.grupaktivitas, tbl_kategori_kas.namakategori, tbl_accjurnal.notransaksi, tbl_accjurnal.kodeacc, tbl_perkiraan.namaacc,
					tbl_accjurnal.tanggal, tbl_accjurnal.keterangan, tbl_accjurnal.matauang, 
					tbl_perkiraan.matauang AS muacc,tbl_accjurnal.rate, tbl_matauang.tipe, 
					acc_posisi_debet(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rdebet, 
					acc_posisi_kredit(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rkredit, 
					tbl_accjurnal.debet,tbl_accjurnal.kredit,tbl_perkiraan.kelompok 
					FROM tbl_accjurnal 
					INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc) 
					INNER JOIN tbl_matauang ON (tbl_accjurnal.matauang = tbl_matauang.matauang) 
					LEFT JOIN tbl_kategori_kas ON (tbl_accjurnal.kategori_kas = tbl_kategori_kas.kodekategori) 
					WHERE (tbl_accjurnal.tanggal BETWEEN pawal AND pakhir) AND tbl_perkiraan.kasbank = true AND tbl_kategori_kas.grupaktivitas = 'Operasional'
					ORDER BY tbl_accjurnal.kodeacc, tbl_accjurnal.tanggal 
					) AS tbl_tmp GROUP BY tbl_tmp.grupaktivitas, tbl_tmp.namakategori;				
					
		-- INVESTASI ALL --			
		DECLARE curKategoriKasAktivitasINV_Semua CURSOR FOR 				
					SELECT tbl_tmp.grupaktivitas, tbl_tmp.namakategori, SUM(tbl_tmp.debet) as debet, SUM(tbl_tmp.kredit) as kredit, SUM(tbl_tmp.debet) -SUM(tbl_tmp.kredit) as Kas FROM (
					SELECT  tbl_kategori_kas.grupaktivitas, tbl_kategori_kas.namakategori, tbl_accjurnal.notransaksi, tbl_accjurnal.kodeacc, tbl_perkiraan.namaacc,
					tbl_accjurnal.tanggal, tbl_accjurnal.keterangan, tbl_accjurnal.matauang, 
					tbl_perkiraan.matauang AS muacc,tbl_accjurnal.rate, tbl_matauang.tipe, 
					acc_posisi_debet(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rdebet, 
					acc_posisi_kredit(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rkredit, 
					tbl_accjurnal.debet,tbl_accjurnal.kredit,tbl_perkiraan.kelompok 
					FROM tbl_accjurnal 
					INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc) 
					INNER JOIN tbl_matauang ON (tbl_accjurnal.matauang = tbl_matauang.matauang) 
					LEFT JOIN tbl_kategori_kas ON (tbl_accjurnal.kategori_kas = tbl_kategori_kas.kodekategori) 
					WHERE (tbl_accjurnal.tanggal BETWEEN pawal AND pakhir) AND tbl_perkiraan.kasbank = true AND tbl_kategori_kas.grupaktivitas = 'Investasi' 
					ORDER BY tbl_accjurnal.kodeacc, tbl_accjurnal.tanggal 
					) AS tbl_tmp GROUP BY tbl_tmp.grupaktivitas, tbl_tmp.namakategori;		
				
		-- PENDANAAN ALL --			
		DECLARE curKategoriKasAktivitasDNA_Semua CURSOR FOR 				
					SELECT tbl_tmp.grupaktivitas, tbl_tmp.namakategori, SUM(tbl_tmp.debet) as debet, SUM(tbl_tmp.kredit) as kredit, SUM(tbl_tmp.debet) -SUM(tbl_tmp.kredit) as Kas FROM (
					SELECT  tbl_kategori_kas.grupaktivitas, tbl_kategori_kas.namakategori, tbl_accjurnal.notransaksi, tbl_accjurnal.kodeacc, tbl_perkiraan.namaacc,
					tbl_accjurnal.tanggal, tbl_accjurnal.keterangan, tbl_accjurnal.matauang, 
					tbl_perkiraan.matauang AS muacc,tbl_accjurnal.rate, tbl_matauang.tipe, 
					acc_posisi_debet(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rdebet, 
					acc_posisi_kredit(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rkredit, 
					tbl_accjurnal.debet,tbl_accjurnal.kredit,tbl_perkiraan.kelompok 
					FROM tbl_accjurnal 
					INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc) 
					INNER JOIN tbl_matauang ON (tbl_accjurnal.matauang = tbl_matauang.matauang) 
					LEFT JOIN tbl_kategori_kas ON (tbl_accjurnal.kategori_kas = tbl_kategori_kas.kodekategori) 
					WHERE (tbl_accjurnal.tanggal BETWEEN pawal AND pakhir) AND tbl_perkiraan.kasbank = true AND tbl_kategori_kas.grupaktivitas = 'Pendanaan' 
					ORDER BY tbl_accjurnal.kodeacc, tbl_accjurnal.tanggal 
					) AS tbl_tmp GROUP BY tbl_tmp.grupaktivitas, tbl_tmp.namakategori;		
					
		-- TANPA KATEGORI ALL --			
		DECLARE curKategoriKasAktivitasTK_Semua CURSOR FOR 				
					SELECT tbl_tmp.grupaktivitas, tbl_tmp.namakategori, SUM(tbl_tmp.debet) as debet, SUM(tbl_tmp.kredit) as kredit, SUM(tbl_tmp.debet) -SUM(tbl_tmp.kredit) as Kas FROM (
					SELECT  tbl_kategori_kas.grupaktivitas, tbl_kategori_kas.namakategori, tbl_accjurnal.notransaksi, tbl_accjurnal.kodeacc, tbl_perkiraan.namaacc,
					tbl_accjurnal.tanggal, tbl_accjurnal.keterangan, tbl_accjurnal.matauang, 
					tbl_perkiraan.matauang AS muacc,tbl_accjurnal.rate, tbl_matauang.tipe, 
					acc_posisi_debet(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rdebet, 
					acc_posisi_kredit(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) AS rkredit, 
					tbl_accjurnal.debet,tbl_accjurnal.kredit,tbl_perkiraan.kelompok 
					FROM tbl_accjurnal 
					INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc) 
					INNER JOIN tbl_matauang ON (tbl_accjurnal.matauang = tbl_matauang.matauang) 
					LEFT JOIN tbl_kategori_kas ON (tbl_accjurnal.kategori_kas = tbl_kategori_kas.kodekategori) 
					WHERE (tbl_accjurnal.tanggal BETWEEN pawal AND pakhir) AND tbl_perkiraan.kasbank = true AND tbl_kategori_kas.grupaktivitas IS NULL 
					ORDER BY tbl_accjurnal.kodeacc, tbl_accjurnal.tanggal 
					) AS tbl_tmp GROUP BY tbl_tmp.grupaktivitas, tbl_tmp.namakategori;	
								
	-- SALDO AWAL ALL --			
	DECLARE curKategoriKasSA_Semua CURSOR FOR 
					SELECT SUM(tbl_tmp.debet) as debet, SUM(tbl_tmp.kredit) as kredit, SUM(tbl_tmp.debet)-SUM(tbl_tmp.kredit) as saldoawal FROM (

										 SELECT kodeacc, namaacc, kelompok, matauang, rate, sum(rdebet) as rdebet, sum(rkredit) as rkredit, 
                     sum(debet) as debet, sum(kredit) AS kredit FROM ( 
                     SELECT tbl_acc_sa.kodeacc, tbl_perkiraan.kelompok, tbl_perkiraan.namaacc, 
                     tbl_acc_sa.matauang, tbl_acc_sa.rate, acc_posisi_nc_debet(tbl_acc_sa.jumlah, tbl_perkiraan.kelompok) as rdebet, 
                     acc_posisi_nc_kredit(tbl_acc_sa.jumlah, tbl_perkiraan.kelompok) as rkredit, 
                     acc_posisi_nc_debet(hitungrate(tbl_acc_sa.matauang, tbl_acc_sa.rate, tbl_acc_sa.jumlah, 3),tbl_perkiraan.kelompok) AS debet, 
                     acc_posisi_nc_kredit(hitungrate(tbl_acc_sa.matauang, tbl_acc_sa.rate, tbl_acc_sa.jumlah, 3),tbl_perkiraan.kelompok) AS kredit 
                     FROM tbl_acc_sa 
                     INNER JOIN tbl_perkiraan ON (tbl_acc_sa.kodeacc = tbl_perkiraan.kodeacc) 
                     WHERE tbl_acc_sa.tanggal BETWEEN saawal AND pakhir AND tbl_perkiraan.kasbank = true
                     UNION ALL 
                     SELECT tbl_accjurnal.kodeacc, tbl_perkiraan.kelompok, tbl_perkiraan.namaacc, tbl_accjurnal.matauang, 
                     tbl_accjurnal.rate, acc_posisi_debet(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) as rdebet, 
                     acc_posisi_kredit(tbl_accjurnal.jumlah, tbl_accjurnal.posisi) as rkredit, 
                     tbl_accjurnal.debet, tbl_accjurnal.kredit 
                     FROM tbl_accjurnal 
                     INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc) 
                     WHERE (tbl_accjurnal.tanggal BETWEEN saawal AND saakhir) AND tbl_perkiraan.kasbank = true
                     AND (tbl_perkiraan.kelompok IN ('1','2','3')) 
                     ) 
                     As TmpSA  
                     GROUP BY kodeacc, namaacc, kelompok, matauang, rate 	
                     HAVING abs(sum(debet)-sum(kredit)) > 0
										 
					) AS tbl_tmp;			
		

				
	    
BEGIN

    DELETE FROM tbl_acc_tmplrnr;     
    
    lastNumKT = 0; 
    cnt = 0; 
    dTotal = 0; 
    dTotalNoKT = 0; 
    dTotalSA = 0; 
       	
		
	  -- HITUNG SALDO AKTV KATEGORI OPERASIONAL --
			
		dTotalIN = 0;     
		lastNumKT = cnt; 
		cnt := cnt + 1 ; 
		lastNum = cnt; 
		
		
		IF pkodeacc <> '' THEN    

				OPEN curKategoriKasAktivitasOPR;        
				LOOP

					dDebet = 0; dKredit = 0; sPosisi = ''; dNilaiKas = 0; sNamaKt = ''; sGrupAktv = ''; 
									
					FETCH curKategoriKasAktivitasOPR INTO sGrupAktv, sNamaKt, dDebet, dKredit, dNilaiKas ;
					
					EXIT WHEN NOT FOUND;
															
								IF dNilaiKas > 0 THEN
									sPosisi = 'D';
								ELSE
									sPosisi = 'K';
								END IF;
											 
								INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES (sGrupAktv, cnt, sPosisi, sNamaKt, dNilaiKas, 3, user_gen);
								
								cnt := cnt + 1; 
								dTotalIN := dTotalIN + dNilaiKas;

				END LOOP;
				CLOSE curKategoriKasAktivitasOPR;
				
				OPEN curKategoriKasAktivitasTK;        
				LOOP

					dDebet = 0; dKredit = 0; sPosisi = ''; dNilaiKas = 0; sNamaKt = ''; sGrupAktv = ''; 
									
					FETCH curKategoriKasAktivitasTK INTO sGrupAktv, sNamaKt, dDebet, dKredit, dNilaiKas ;
					
					EXIT WHEN NOT FOUND;
								
								IF sNamaKt IS NULL THEN
									sNamaKt = 'Tanpa Kategori';
								END IF;							
															
								IF dNilaiKas > 0 THEN
									sPosisi = 'D';
								ELSE
									sPosisi = 'K';
								END IF;
											 
								INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES (sGrupAktv, cnt, sPosisi, sNamaKt, dNilaiKas, 3, user_gen);
								
								cnt := cnt + 1; 
								dTotalIN := dTotalIN + dNilaiKas;

				END LOOP;
				CLOSE curKategoriKasAktivitasTK;
    
		ELSE
		
				OPEN curKategoriKasAktivitasOPR_Semua;        
				LOOP

					dDebet = 0; dKredit = 0; sPosisi = ''; dNilaiKas = 0; sNamaKt = ''; sGrupAktv = ''; 
									
					FETCH curKategoriKasAktivitasOPR_Semua INTO sGrupAktv, sNamaKt, dDebet, dKredit, dNilaiKas ;
					
					EXIT WHEN NOT FOUND;
						
							
								IF dNilaiKas > 0 THEN
									sPosisi = 'D';
								ELSE
									sPosisi = 'K';
								END IF;
											 
								INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES (sGrupAktv, cnt, sPosisi, sNamaKt, dNilaiKas, 3, user_gen);
								
								cnt := cnt + 1; 
								dTotalIN := dTotalIN + dNilaiKas;

				END LOOP;
				CLOSE curKategoriKasAktivitasOPR_Semua;
				
				OPEN curKategoriKasAktivitasTK_Semua;        
				LOOP

					dDebet = 0; dKredit = 0; sPosisi = ''; dNilaiKas = 0; sNamaKt = ''; sGrupAktv = ''; 
									
					FETCH curKategoriKasAktivitasTK_Semua INTO sGrupAktv, sNamaKt, dDebet, dKredit, dNilaiKas ;
					
					EXIT WHEN NOT FOUND;
								
								IF sNamaKt IS NULL THEN
									sNamaKt = 'Tanpa Kategori';
								END IF;							
															
								IF dNilaiKas > 0 THEN
									sPosisi = 'D';
								ELSE
									sPosisi = 'K';
								END IF;
											 
								INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES (sGrupAktv, cnt, sPosisi, sNamaKt, dNilaiKas, 3, user_gen);
								
								cnt := cnt + 1; 
								dTotalIN := dTotalIN + dNilaiKas;

				END LOOP;
				CLOSE curKategoriKasAktivitasTK_Semua;
		
		END IF;
	
		IF cnt > lastNumKT + 1 THEN
				
				INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES (sGrupAktv, lastNumKT , 'HD', 'Arus Kas Dari Kegiatan Operasional', 0, 1, user_gen);
				cnt := cnt + 1 ; 
				
				INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub2, nilai, setsub, usergen) VALUES (sGrupAktv, cnt, 'TH', 'Total', dTotalIN , 2, user_gen);
				cnt := cnt + 1 ; 
				
				dTotal := dTotal + dTotalIN;
				 
		END IF;
            
		-- END SALDO AKTV KATEGORI OPERASIONAL--		
		
		
		 -- HITUNG SALDO AKTV KATEGORI INVESTASI --
			
		dTotalIN = 0;     
		lastNumKT = cnt; 
		cnt := cnt + 1 ; 
		lastNum = cnt; 
		
		
		IF pkodeacc <> '' THEN    

				OPEN curKategoriKasAktivitasINV;        
				LOOP

					dDebet = 0; dKredit = 0; sPosisi = ''; dNilaiKas = 0; sNamaKt = ''; sGrupAktv = ''; 
									
					FETCH curKategoriKasAktivitasINV INTO sGrupAktv, sNamaKt, dDebet, dKredit, dNilaiKas ;
					
					EXIT WHEN NOT FOUND;
															
								IF dNilaiKas > 0 THEN
									sPosisi = 'D';
								ELSE
									sPosisi = 'K';
								END IF;
											 
								INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES (sGrupAktv, cnt, sPosisi, sNamaKt, dNilaiKas, 3, user_gen);
								
								cnt := cnt + 1; 
								dTotalIN := dTotalIN + dNilaiKas;

				END LOOP;
				CLOSE curKategoriKasAktivitasINV;
    
		ELSE
		
				OPEN curKategoriKasAktivitasINV_Semua;        
				LOOP

					dDebet = 0; dKredit = 0; sPosisi = ''; dNilaiKas = 0; sNamaKt = ''; sGrupAktv = ''; 
									
					FETCH curKategoriKasAktivitasINV_Semua INTO sGrupAktv, sNamaKt, dDebet, dKredit, dNilaiKas ;
					
					EXIT WHEN NOT FOUND;
							
								IF dNilaiKas > 0 THEN
									sPosisi = 'D';
								ELSE
									sPosisi = 'K';
								END IF;
											 
								INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES (sGrupAktv, cnt, sPosisi, sNamaKt, dNilaiKas, 3, user_gen);
								
								cnt := cnt + 1; 
								dTotalIN := dTotalIN + dNilaiKas;

				END LOOP;
				CLOSE curKategoriKasAktivitasINV_Semua;
		
		END IF;
	
		IF cnt > lastNumKT + 1 THEN
			
				INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES (sGrupAktv, lastNumKT , 'HD', 'Arus Kas Dari Kegiatan Investasi', 0, 1, user_gen);
				cnt := cnt + 1 ; 
				
				INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub2, nilai, setsub, usergen) VALUES (sGrupAktv, cnt, 'TH', 'Total', dTotalIN , 2, user_gen);
				cnt := cnt + 1 ; 
				
				dTotal := dTotal + dTotalIN;
				 
		END IF;
            
		-- END SALDO AKTV KATEGORI INVESTASI --		
		
		
		-- HITUNG SALDO AKTV KATEGORI PENDANAAN --
			
		dTotalIN = 0;     
		lastNumKT = cnt; 
		cnt := cnt + 1 ; 
		lastNum = cnt; 
		
		
		IF pkodeacc <> '' THEN    

				OPEN curKategoriKasAktivitasDNA;        
				LOOP

					dDebet = 0; dKredit = 0; sPosisi = ''; dNilaiKas = 0; sNamaKt = ''; sGrupAktv = ''; 
									
					FETCH curKategoriKasAktivitasDNA INTO sGrupAktv, sNamaKt, dDebet, dKredit, dNilaiKas ;
					
					EXIT WHEN NOT FOUND;
														
								IF dNilaiKas > 0 THEN
									sPosisi = 'D';
								ELSE
									sPosisi = 'K';
								END IF;
											 
								INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES (sGrupAktv, cnt, sPosisi, sNamaKt, dNilaiKas, 3, user_gen);
								
								cnt := cnt + 1; 
								dTotalIN := dTotalIN + dNilaiKas;

				END LOOP;
				CLOSE curKategoriKasAktivitasDNA;
    
		ELSE
		
				OPEN curKategoriKasAktivitasDNA_Semua;        
				LOOP

					dDebet = 0; dKredit = 0; sPosisi = ''; dNilaiKas = 0; sNamaKt = ''; sGrupAktv = ''; 
									
					FETCH curKategoriKasAktivitasDNA_Semua INTO sGrupAktv, sNamaKt, dDebet, dKredit, dNilaiKas ;
					
					EXIT WHEN NOT FOUND;
															
								IF dNilaiKas > 0 THEN
									sPosisi = 'D';
								ELSE
									sPosisi = 'K';
								END IF;
											 
								INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES (sGrupAktv, cnt, sPosisi, sNamaKt, dNilaiKas, 3, user_gen);
								
								cnt := cnt + 1; 
								dTotalIN := dTotalIN + dNilaiKas;

				END LOOP;
				CLOSE curKategoriKasAktivitasDNA_Semua;
		
		END IF;
	
		IF cnt > lastNumKT + 1 THEN
			
				INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES (sGrupAktv, lastNumKT , 'HD', 'Arus Kas Dari Kegiatan Pendanaan', 0, 1, user_gen);
				cnt := cnt + 1 ; 
				
				INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub2, nilai, setsub, usergen) VALUES (sGrupAktv, cnt, 'TH', 'Total', dTotalIN , 2, user_gen);
				cnt := cnt + 1 ; 
				
				dTotal := dTotal + dTotalIN;
				 
		END IF;
            
		-- END SALDO AKTV KATEGORI PENDANAAN --		

				
		-- HITUNG SALDO AWAL --
		
		IF pkodeacc <> '' THEN  
				
			OPEN curKategoriKasSA;
				
			LOOP

				dDebet = 0; 
				dKredit = 0;
								
				FETCH curKategoriKasSA INTO dDebet, dKredit;
				
				EXIT WHEN NOT FOUND;
						
						dTotalSA :=  COALESCE(dDebet,0) - COALESCE(dKredit,0);

			END LOOP;
				CLOSE curKategoriKasSA;
				
		ELSE
		
			OPEN curKategoriKasSA_Semua;				
			LOOP

				dDebet = 0; 
				dKredit = 0;
								
				FETCH curKategoriKasSA_Semua INTO dDebet, dKredit;
				
				EXIT WHEN NOT FOUND;
						
						dTotalSA :=  COALESCE(dDebet,0) - COALESCE(dKredit,0);

			END LOOP;
			CLOSE curKategoriKasSA_Semua;
		
		END IF;
        
		-- END SALDO AWAL --
		
		
       
		-- HITUNG FOOTER --

		dTotal := dTotal + COALESCE(dTotalSA,0);
		dSelisihKas := dTotal - COALESCE(dTotalSA,0);
		
		IF dSelisihKas > 0 THEN
			sKasSelisihKet = 'Kenaikan Kas';
		ELSE
			sKasSelisihKet = 'Penurunan Kas';
		END IF;
		
		INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES ('total', cnt, 'HD', sKasSelisihKet, dSelisihKas, 1, user_gen);
		cnt := cnt + 1;    
			 
		INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES ('total', cnt, 'HD', 'Saldo Awal Kas', dTotalSA, 1, user_gen);
		cnt := cnt + 1 ;        

		INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES ('total', cnt, 'TH', 'Saldo Akhir Kas', dTotal,  1, user_gen);
		cnt := cnt + 1 ; 

  RETURN 0;
END;

$$;


ALTER FUNCTION public.acc_genrep_aruskas(saawal timestamp without time zone, saakhir timestamp without time zone, pawal timestamp without time zone, pakhir timestamp without time zone, user_gen character varying, pmatauang character varying, pkodeacc character varying, prate numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: acc_genrep_aruskas_tk(timestamp without time zone, timestamp without time zone, timestamp without time zone, timestamp without time zone, timestamp without time zone, timestamp without time zone, timestamp without time zone, timestamp without time zone, character varying, character varying, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION acc_genrep_aruskas_tk(saawal_ncs timestamp without time zone, saakhir_ncs timestamp without time zone, pawal_ncs timestamp without time zone, pakhir_ncs timestamp without time zone, saawal_nc timestamp without time zone, saakhir_nc timestamp without time zone, pawal_nc timestamp without time zone, pakhir_nc timestamp without time zone, user_gen character varying, pmatauang character varying, prate numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$ 
	
	-- DECLARE icnt INTEGER;
	DECLARE 
    nTotalOperasional NUMERIC = 0;
    nTotalInvestasi NUMERIC = 0;
    nTotalPendanaan NUMERIC = 0;
    sKodeAcc VARCHAR(30);
    sNamaAcc VARCHAR(100);
    nNilaiSelisih NUMERIC = 0;
    sKelompok VARCHAR(2);
    sAktivitas VARCHAR(25);
    sParentAcc VARCHAR(30);
    nKasBersih NUMERIC = 0;
    nKasPeriodeKemarin NUMERIC = 0;
    nKasPeriodeBerjalan NUMERIC = 0;
	sPerkSetting VARCHAR (30);
    iSort INTEGER := 1;

    DECLARE perbandinganNeraca CURSOR FOR
        SELECT tbl_acc_tmplrnr.kodeacc as kode_saatini, tbl_acc_tmplrnr.sub4 as nama_saatini, (COALESCE(tbl_acc_tmplrnr.nilai, 0) - COALESCE(tbl_acc_tmplrnr_tmp.nilai, 0)) as nilai_perbandingan, tbl_perkiraan.kelompok, tbl_perkiraan.aktivitas
        -- SELECT tbl_acc_tmplrnr.kodeacc as kode_saatini, tbl_acc_tmplrnr.sub4 as nama_saatini, (tbl_acc_tmplrnr.nilai - tbl_acc_tmplrnr_tmp.nilai) as nilai_perbandingan, tbl_perkiraan.kelompok, tbl_perkiraan.aktivitas
        FROM tbl_acc_tmplrnr
        FULL OUTER JOIN tbl_acc_tmplrnr_tmp 
        ON tbl_acc_tmplrnr.kodeacc = tbl_acc_tmplrnr_tmp.kodeacc
        INNER JOIN tbl_perkiraan
        ON tbl_acc_tmplrnr.kodeacc = tbl_perkiraan.kodeacc
        WHERE tipe != 'H';

BEGIN
	-- icnt = 1;
	UPDATE tbl_tmp SET cntlevelrep = 1; 
  	UPDATE tbl_tmp SET cntsortrep = 0; 	
  	DELETE FROM tbl_acc_tmplrnr;
	
    -- buat tabel khusus untuk menampung nilai arus kas
    DROP TABLE IF EXISTS tbl_aruskas_tl_tmp;
    CREATE TABLE tbl_aruskas_tl_tmp AS SELECT * FROM tbl_acc_tmplrnr;
	
	-- ambil nilai neraca periode sebelumnya
    PERFORM "acc_genrep_neraca"(saawal_ncs, saakhir_ncs, pawal_ncs, pakhir_ncs, user_gen, pmatauang, prate, pdesdigit);
    -- buat tabel pembantu untuk simpan nilai neraca sebelumnya
    DROP TABLE IF EXISTS tbl_acc_tmplrnr_tmp;
    CREATE TABLE tbl_acc_tmplrnr_tmp AS SELECT * FROM tbl_acc_tmplrnr; 

    -- ambil nilai neraca periode berjalan
    PERFORM "acc_genrep_neraca"(saawal_nc, saakhir_nc, pawal_nc, pakhir_nc, user_gen, pmatauang, prate, pdesdigit);

    -- input kelompok operasional
    OPEN perbandinganNeraca;
	INSERT INTO tbl_aruskas_tl_tmp(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES ('Operasional', 0, 'HD', 'ARUS KAS DARI KEGIATAN OPERASIONAL', 0, 1, user_gen);
    -- nTotalOperasional := nTotalOperasional + nLabaRugi;
    LOOP
        FETCH perbandinganNeraca INTO sKodeAcc, sNamaAcc, nNilaiSelisih, sKelompok, sAktivitas;
        EXIT WHEN NOT FOUND;
        IF(sKelompok = '1' OR sKelompok = '2' OR sKelompok = '3') THEN
            IF(sAktivitas = 'Operasional') THEN
                SELECT namaacc, parentacc INTO sNamaAcc, sParentAcc FROM tbl_perkiraan WHERE kodeacc = sKodeAcc;

                IF(nNilaiSelisih != 0 AND sParentAcc != '1-1100') THEN
                    IF((sKelompok = '1')) THEN
                        nNilaiSelisih := nNilaiSelisih * -1;
                    END IF;

                    iSort := iSort + 1;
                    INSERT INTO tbl_aruskas_tl_tmp(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES (sKodeAcc, iSort, '', sNamaAcc, nNilaiSelisih, 3, user_gen);
                    nTotalOperasional := nTotalOperasional + nNilaiSelisih;
                END IF;
            END IF;
        END IF;
    END LOOP;
    iSort := iSort + 1;
	INSERT INTO tbl_aruskas_tl_tmp(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES ('Total', iSort, 'TH', 'Total', nTotalOperasional, 3, user_gen);
    CLOSE perbandinganNeraca;

    -- input kelompok pendanaan
    OPEN perbandinganNeraca;
    iSort := iSort + 1;
    INSERT INTO tbl_aruskas_tl_tmp(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES ('Pendanaan', iSort, 'HD', 'ARUS KAS DARI KEGIATAN PENDANAAN', 0, 1, user_gen);
    LOOP
        FETCH perbandinganNeraca INTO sKodeAcc, sNamaAcc, nNilaiSelisih, sKelompok, sAktivitas;
        EXIT WHEN NOT FOUND;
        IF(sKelompok = '1' OR sKelompok = '2' OR sKelompok = '3') THEN
            IF(sAktivitas = 'Pendanaan') THEN
                SELECT namaacc, parentacc INTO sNamaAcc, sParentAcc FROM tbl_perkiraan WHERE kodeacc = sKodeAcc;

                IF(nNilaiSelisih != 0 AND sParentAcc != '1-1100') THEN
                    IF((sKelompok = '1')) THEN
                        nNilaiSelisih := nNilaiSelisih * -1;
                    END IF;

                    iSort := iSort + 1;
                    INSERT INTO tbl_aruskas_tl_tmp(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES (sKodeAcc, iSort, '', sNamaAcc, nNilaiSelisih, 3, user_gen);
                    nTotalPendanaan := nTotalPendanaan + nNilaiSelisih;
                END IF;
            END IF;
        END IF;
    END LOOP;
    iSort := iSort + 1;
	INSERT INTO tbl_aruskas_tl_tmp(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES ('Total', iSort, 'TH', 'Total', nTotalPendanaan, 3, user_gen);
    CLOSE perbandinganNeraca;

    -- input kelompok investasi
    OPEN perbandinganNeraca;
    iSort := iSort + 1;
    INSERT INTO tbl_aruskas_tl_tmp(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES ('Investasi', iSort, 'HD', 'ARUS KAS DARI KEGIATAN INVESTASI', 0, 1, user_gen);
    LOOP
        FETCH perbandinganNeraca INTO sKodeAcc, sNamaAcc, nNilaiSelisih, sKelompok, sAktivitas;
        EXIT WHEN NOT FOUND;
        IF(sKelompok = '1' OR sKelompok = '2' OR sKelompok = '3') THEN
            IF(sAktivitas = 'Investasi') THEN
                SELECT namaacc, parentacc INTO sNamaAcc, sParentAcc FROM tbl_perkiraan WHERE kodeacc = sKodeAcc;

                IF(nNilaiSelisih != 0 AND sParentAcc != '1-1100') THEN
                    IF((sKelompok = '1')) THEN
                        nNilaiSelisih := nNilaiSelisih * -1;
                    END IF;

                    iSort := iSort + 1;
                    INSERT INTO tbl_aruskas_tl_tmp(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES (sKodeAcc, iSort, '', sNamaAcc, nNilaiSelisih, 3, user_gen);
                    nTotalInvestasi := nTotalInvestasi + nNilaiSelisih;
                END IF;
            END IF;
        END IF;
    END LOOP;
    iSort := iSort + 1;
	INSERT INTO tbl_aruskas_tl_tmp(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES ('Total', iSort, 'TH', 'Total', nTotalInvestasi, 3, user_gen);
    CLOSE perbandinganNeraca;

    -- hitung total aktivitas
    nKasBersih := nTotalOperasional + nTotalPendanaan + nTotalInvestasi;
    iSort := iSort + 1;
    INSERT INTO tbl_aruskas_tl_tmp(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES ('Kas Bersih', iSort, 'TH', 'KAS BERSIH', nKasBersih, 1, user_gen);

    -- ambil nilai kasbank periode sebelumnya
    SELECT SUM(nilai) AS totalkas INTO nKasPeriodeKemarin FROM tbl_acc_tmplrnr_tmp INNER JOIN tbl_perkiraan ON tbl_acc_tmplrnr_tmp.kodeacc = tbl_perkiraan.kodeacc WHERE tipe != 'H' AND tbl_perkiraan.parentacc = '1-1100';
    iSort := iSort + 1;
    INSERT INTO tbl_aruskas_tl_tmp(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES('SALDO AWAL KAS/SETARA KAS', iSort, 'TH', 'SALDO AWAL KAS/SETARA KAS', COALESCE(nKasPeriodeKemarin, 0), 1, user_gen);

    -- ambil nilai kasbank periode berjalan
    SELECT SUM(nilai) AS totalkas INTO nKasPeriodeBerjalan FROM tbl_acc_tmplrnr INNER JOIN tbl_perkiraan ON tbl_acc_tmplrnr.kodeacc = tbl_perkiraan.kodeacc WHERE tipe != 'H' AND tbl_perkiraan.parentacc = '1-1100';
    iSort := iSort + 1;
    INSERT INTO tbl_aruskas_tl_tmp(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES('SALDO AKHIR KAS/SETARA KAS', iSort, 'TH', 'SALDO AKHIR KAS/SETARA KAS', COALESCE(nKasPeriodeBerjalan, 0), 1, user_gen);

    RETURN nKasBersih;
END

$$;


ALTER FUNCTION public.acc_genrep_aruskas_tk(saawal_ncs timestamp without time zone, saakhir_ncs timestamp without time zone, pawal_ncs timestamp without time zone, pakhir_ncs timestamp without time zone, saawal_nc timestamp without time zone, saakhir_nc timestamp without time zone, pawal_nc timestamp without time zone, pakhir_nc timestamp without time zone, user_gen character varying, pmatauang character varying, prate numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: acc_genrep_labarugi(timestamp without time zone, timestamp without time zone, timestamp without time zone, timestamp without time zone, character varying, character varying, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION acc_genrep_labarugi(saawal timestamp without time zone, saakhir timestamp without time zone, pawal timestamp without time zone, pakhir timestamp without time zone, user_gen character varying, pmatauang character varying, prate numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$ 

  DECLARE icnt INTEGER;
  DECLARE sKodeAcc VARCHAR(50);
  DECLARE sNama VARCHAR(100);
  DECLARE sTipe VARCHAR(5);
  DECLARE dTotal NUMERIC; 
  DECLARE dumpi INTEGER;
  DECLARE sortRep INTEGER;
  DECLARE dPendapatan NUMERIC;
  DECLARE dHpp NUMERIC;
  DECLARE dLabaKotor NUMERIC;
  DECLARE dBiaya NUMERIC;
  DECLARE dPendapatanLain NUMERIC;    
  DECLARE dBiayaLain NUMERIC; 
  
BEGIN

  icnt = 1;
  UPDATE tbl_tmp SET cntlevelrep = 1; 
        UPDATE tbl_tmp SET cntsortrep = 0;  
        DELETE FROM tbl_acc_tmplrnr; 


  dumpi := proseslap_ns(saawal, saakhir, pawal, pakhir, user_gen, pmatauang, prate, pdesdigit);

  -- STARTING GEN AKTIVA --

  sKodeAcc = '4-0000';
  sNama = 'PENDAPATAN';
  sTipe = 'H';
  
  dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, 0, 0, user_gen);  
        dTotal := acc_genrep_lrnr(sKodeAcc, user_gen);
  dPendapatan = dTotal;

  sNama = 'TOTAL PENDAPATAN';
  sTipe = 'TH';

  SELECT cntsortrep INTO sortRep FROM tbl_tmp;  
  sortRep = sortRep + 1;
        dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, dTotal, sortRep, user_gen);
  UPDATE tbl_tmp SET cntsortrep = sortRep; 


  -- STARTING GEN HPP --

  sKodeAcc = '5-0000';
  sNama = 'HPP';
  sTipe = 'H';
  
  dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, 0, 0, user_gen);  
        dTotal := acc_genrep_lrnr(sKodeAcc, user_gen);
  dHpp = dTotal;
  
  sNama = 'TOTAL HPP';
  sTipe = 'TH';

  SELECT cntsortrep INTO sortRep FROM tbl_tmp;  
  sortRep = sortRep + 1;
        dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, dTotal, sortRep, user_gen);
  UPDATE tbl_tmp SET cntsortrep = sortRep; 

  

  -- TOTAL KEWAJIBAN DAN MODAL --
  sKodeAcc = 'A-0000';
  sNama = 'LABA KOTOR';
  sTipe = 'TH';
    
  sortRep = sortRep + 1;
  dTotal = dPendapatan - dHpp;
  dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, dTotal, sortRep, user_gen);
  dLabaKotor = dTotal;

  -- SPASI --
  sKodeAcc = 'A-0001'; -- modif yana 07032024 : tambah kodeacc pembeda agar berurutan
  sNama = '';
  sTipe = 'H';
  SELECT cntsortrep INTO sortRep FROM tbl_tmp;  
  sortRep = sortRep + 1;
        dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, 0, sortRep, user_gen);
  UPDATE tbl_tmp SET cntsortrep = sortRep; 

  

  -- STARTING BIAYA / BEBAN --
  UPDATE tbl_tmp SET cntlevelrep = 1;
  sKodeAcc = '6-0000';
  sNama = 'BIAYA';
  sTipe = 'H';
    
  sortRep = sortRep + 1;
  dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, 0, sortRep, user_gen);  
        dTotal := acc_genrep_lrnr(sKodeAcc, user_gen);  
  dBiaya = dTotal;
  
  sNama = 'TOTAL BIAYA';
  sTipe = 'TH';

  SELECT cntsortrep INTO sortRep FROM tbl_tmp;  
  sortRep = sortRep + 1;
        dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, dTotal, sortRep, user_gen);
  UPDATE tbl_tmp SET cntsortrep = sortRep; 


  
  -- STARTING PENDAPATAN LAIN --
  UPDATE tbl_tmp SET cntlevelrep = 1;
  sKodeAcc = '7-0000';
  sNama = 'PENDAPATAN LAIN';
  sTipe = 'H';
    
  sortRep = sortRep + 1;
  dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, 0, sortRep, user_gen);  
        dTotal := acc_genrep_lrnr(sKodeAcc, user_gen);
  dPendapatanLain = dTotal;
  
  sNama = 'TOTAL PENDAPATAN LAIN';
  sTipe = 'TH';

  SELECT cntsortrep INTO sortRep FROM tbl_tmp;  
  sortRep = sortRep + 1;
        dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, dTotal, sortRep, user_gen);
  UPDATE tbl_tmp SET cntsortrep = sortRep; 


  -- STARTING BIAYA LAIN --
  UPDATE tbl_tmp SET cntlevelrep = 1;
  sKodeAcc = '8-0000';
  sNama = 'BIAYA LAIN';
  sTipe = 'H';
    
  sortRep = sortRep + 1;
  dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, 0, sortRep, user_gen);  
        dTotal := acc_genrep_lrnr(sKodeAcc, user_gen);  
        dBiayaLain = dTotal;
  
  sNama = 'TOTAL BIAYA';
  sTipe = 'TH';

  SELECT cntsortrep INTO sortRep FROM tbl_tmp;  
  sortRep = sortRep + 1;
        dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, dTotal, sortRep, user_gen);
  UPDATE tbl_tmp SET cntsortrep = sortRep; 


  
  -- TOTAL KEWAJIBAN DAN MODAL --
  sKodeAcc = '0-0000';
  sNama = 'LABA / RUGI';
  sTipe = 'TH';
    
  sortRep = sortRep + 1;
  dTotal = (dLabaKotor - dBiaya) + (dPendapatanLain - dBiayaLain);
  dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, dTotal, sortRep, user_gen);
  

  RETURN dTotal;
END;

$$;


ALTER FUNCTION public.acc_genrep_labarugi(saawal timestamp without time zone, saakhir timestamp without time zone, pawal timestamp without time zone, pakhir timestamp without time zone, user_gen character varying, pmatauang character varying, prate numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: acc_genrep_lrnr(character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION acc_genrep_lrnr(pparent character varying, user_gen character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$ 

	DECLARE icnt INTEGER;
	DECLARE sKodeAcc VARCHAR(50);
	DECLARE sTipe VARCHAR(5);
	DECLARE recData RECORD;
	DECLARE dNilai NUMERIC;
	DECLARE cntRecData INTEGER;
	DECLARE subPos INTEGER;
	DECLARE sortRep INTEGER;
	DECLARE dResTotal NUMERIC;
	DECLARE dTotal NUMERIC;
	DECLARE sKlp VARCHAR(5);
	DECLARE dumpi INTEGER;
	
BEGIN

	icnt = 1;
	subPos = 0;
	dTotal = 0;	
	
	SELECT cntlevelrep INTO subPos FROM tbl_tmp;
	subPos = subPos + 1;

	FOR recData IN (SELECT tbl_perkiraan.kodeacc, tbl_perkiraan.namaacc, tbl_perkiraan.tipe, tbl_perkiraan.kelompok  
			FROM tbl_perkiraan WHERE tbl_perkiraan.parentacc = pparent
			ORDER BY tbl_perkiraan.kodeacc) LOOP

		cntRecData = 0;
		icnt = icnt + 1;
		sKodeAcc = recData.kodeacc;
		sTipe = recData.tipe;	
		sKlp = recData.kelompok;

		SELECT cntsortrep INTO sortRep FROM tbl_tmp;
		sortRep = sortRep + 1;
		UPDATE tbl_tmp SET cntsortrep = sortRep;

		--SELECT nilai INTO dNilai FROM tbl_acc_lrnr WHERE (bulan=pbulan AND tahun=ptahun) AND (kodeacc=sKodeAcc); 
		IF (sKlp = '1') THEN
			SELECT ndebet-nkredit INTO dNilai 
			FROM tbl_acctmpns
			WHERE (usergen = user_gen) AND (kodeacc=sKodeAcc); 
		ELSEIF (sKlp = '2' OR sKlp = '3') THEN
			SELECT nkredit-ndebet INTO dNilai 
			FROM tbl_acctmpns
			WHERE (usergen = user_gen) AND (kodeacc=sKodeAcc); 
		ELSEIF (sKlp = '5' OR sKlp = '6' OR sKlp = '8') THEN 
			SELECT lrdebet-lrkredit INTO dNilai 
			FROM tbl_acctmpns
			WHERE (usergen = user_gen) AND (kodeacc=sKodeAcc); 
		ELSEIF (sKlp = '4' OR sKlp = '7') THEN 
			SELECT lrkredit-lrdebet INTO dNilai 
			FROM tbl_acctmpns
			WHERE (usergen = user_gen) AND (kodeacc=sKodeAcc); 
		END IF;
		
		
		dTotal = dTotal + COALESCE(dNilai,0);
		dumpi := acc_genrep_posl(subPos, sKodeAcc, sTipe, recData.namaacc, dNilai, sortRep, user_gen);
			
		UPDATE tbl_tmp SET cntlevelrep = subPos;
		
		dResTotal := acc_genrep_lrnr(sKodeAcc, user_gen);
		
		
		IF (sTipe = 'H') THEN
			SELECT cntsortrep INTO sortRep FROM tbl_tmp;
			sortRep = sortRep + 1;
			UPDATE tbl_tmp SET cntsortrep = sortRep;
			dumpi := acc_genrep_posl(subPos, sKodeAcc, 'TH', 'TOTAL ' || recData.namaacc, dResTotal, sortRep, user_gen);
			dTotal = dTotal + dResTotal;
		END IF;
		
	END LOOP;
	
	RETURN dTotal;
END;
$$;


ALTER FUNCTION public.acc_genrep_lrnr(pparent character varying, user_gen character varying) OWNER TO sysi5adm;

--
-- Name: acc_genrep_neraca(timestamp without time zone, timestamp without time zone, timestamp without time zone, timestamp without time zone, character varying, character varying, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION acc_genrep_neraca(saawal timestamp without time zone, saakhir timestamp without time zone, pawal timestamp without time zone, pakhir timestamp without time zone, user_gen character varying, pmatauang character varying, prate numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$ 

	DECLARE icnt INTEGER;
	DECLARE sKodeAcc VARCHAR(50);
	DECLARE sNama VARCHAR(100);
	DECLARE sTipe VARCHAR(5);
	DECLARE dTotal NUMERIC;	
	DECLARE dumpi INTEGER;
	DECLARE sortRep INTEGER;
	DECLARE dKewajiban NUMERIC;
	DECLARE dModal NUMERIC;
	
BEGIN

	icnt = 1;
	UPDATE tbl_tmp SET cntlevelrep = 1; 
        UPDATE tbl_tmp SET cntsortrep = 0; 	
        DELETE FROM tbl_acc_tmplrnr; 


	dumpi := proseslap_ns(saawal, saakhir, pawal, pakhir, user_gen, pmatauang, prate, pdesdigit);

	-- STARTING GEN AKTIVA --

	sKodeAcc = '1-0000';
	sNama = 'AKTIVA';
	sTipe = 'H';
	
	dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, 0, 0, user_gen);	
        dTotal := acc_genrep_lrnr(sKodeAcc, user_gen);

	sNama = 'TOTAL AKTIVA';
	sTipe = 'TH';

	SELECT cntsortrep INTO sortRep FROM tbl_tmp;	
	sortRep = sortRep + 1;
        dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, dTotal, sortRep, user_gen);
	UPDATE tbl_tmp SET cntsortrep = sortRep; 


	-- SPASI --
	sNama = '';
	sTipe = 'H';
	SELECT cntsortrep INTO sortRep FROM tbl_tmp;	
	sortRep = sortRep + 1;
        dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, 0, sortRep, user_gen);
	UPDATE tbl_tmp SET cntsortrep = sortRep; 

	

	-- STARTING GEN KEWAJIBAN --
	UPDATE tbl_tmp SET cntlevelrep = 1;
	sKodeAcc = '2-0000';
	sNama = 'KEWAJIBAN';
	sTipe = 'H';
		
	sortRep = sortRep + 1;
	dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, 0, sortRep, user_gen);	
        dTotal := acc_genrep_lrnr(sKodeAcc, user_gen);
	dKewajiban = dTotal;
	
	sNama = 'TOTAL KEWAJIBAN';
	sTipe = 'TH';

	SELECT cntsortrep INTO sortRep FROM tbl_tmp;	
	sortRep = sortRep + 1;
        dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, dTotal, sortRep, user_gen);
	UPDATE tbl_tmp SET cntsortrep = sortRep; 


	
	-- STARTING GEN MODAL --
	UPDATE tbl_tmp SET cntlevelrep = 1;
	sKodeAcc = '3-0000';
	sNama = 'MODAL';
	sTipe = 'H';
		
	sortRep = sortRep + 1;
	dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, 0, sortRep, user_gen);	
        dTotal := acc_genrep_lrnr(sKodeAcc, user_gen);
	dModal = dTotal;
	
	sNama = 'TOTAL MODAL';
	sTipe = 'TH';

	SELECT cntsortrep INTO sortRep FROM tbl_tmp;	
	sortRep = sortRep + 1;
        dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, dTotal, sortRep, user_gen);
	UPDATE tbl_tmp SET cntsortrep = sortRep; 





	-- TOTAL KEWAJIBAN DAN MODAL --
	sKodeAcc = '0-0000';
	sNama = 'KEWAJIBAN & MODAL';
	sTipe = 'TH';
		
	sortRep = sortRep + 1;
	dTotal = dKewajiban + dModal;
	dumpi := acc_genrep_posl(1, sKodeAcc, sTipe, sNama, dTotal, sortRep, user_gen);


	RETURN dTotal;
END;
$$;


ALTER FUNCTION public.acc_genrep_neraca(saawal timestamp without time zone, saakhir timestamp without time zone, pawal timestamp without time zone, pakhir timestamp without time zone, user_gen character varying, pmatauang character varying, prate numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: acc_genrep_neraca_selisih(timestamp without time zone, timestamp without time zone, timestamp without time zone, timestamp without time zone, timestamp without time zone, timestamp without time zone, timestamp without time zone, character varying, character varying, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION acc_genrep_neraca_selisih(saawal timestamp without time zone, saakhir1 timestamp without time zone, saakhir2 timestamp without time zone, pawal1 timestamp without time zone, pakhir1 timestamp without time zone, pawal2 timestamp without time zone, pakhir2 timestamp without time zone, user_gen character varying, pmatauang character varying, prate numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$ 
	
	DECLARE icnt INTEGER;
	DECLARE 
    sKodeAcc VARCHAR(30);
    dSelisih NUMERIC;
    sTipeAcc VARCHAR(10); -- Misalnya "SelisihNeraca"
    sSubPos INTEGER; -- Misalnya 1
    sNamaAcc VARCHAR(100); -- Nama akun
    iSort INTEGER; -- Nomor urut
    dSaldoAwal NUMERIC;
    dSaldoAkhir NUMERIC;
		sortRep INTEGER := 2;
		sParentAcc VARCHAR(10);
		sKelompok VARCHAR(5);
		sTotalOpTam NUMERIC = 0;
		sTotalOpMin NUMERIC = 0;
		sTotalInvesTam NUMERIC = 0;
		sTotalInvesMin NUMERIC = 0;
		sTotalPendanaanTam NUMERIC = 0;
		sTotalPendanaanMin NUMERIC = 0;
		sBersih NUMERIC = 0;
		sKeterangan VARCHAR(100);
		sLabaRugi NUMERIC = 0;
		sKasPeriodeBefore NUMERIC = 0;
		sKasPeriodeNow NUMERIC = 0;
		sAktivitas VARCHAR(15);

BEGIN
	icnt = 1;
	UPDATE tbl_tmp SET cntlevelrep = 1; 
  	UPDATE tbl_tmp SET cntsortrep = 0; 	
  	DELETE FROM tbl_acc_tmplrnr;
	
	-- proses laba rugi
	PERFORM "acc_genrep_labarugi"(saawal, saakhir1, pawal1, pakhir1, user_gen, pmatauang, prate, pdesdigit);
	DELETE FROM tbl_acc_tmplrnr WHERE kodeacc != '0-0000'; -- hapus nilai selain laba rugi
	UPDATE tbl_acc_tmplrnr SET urut = 1, tipeacc = '', sub1 = null, sub3 = 'LABA / RUGI', setsub = '3' WHERE kodeacc = '0-0000';
	SELECT nilai INTO sLabaRugi FROM tbl_acc_tmplrnr;
	
	-- Hitung saldo awal neraca untuk periode sebelumnya
    PERFORM "proseslap_ns"(saawal, saakhir2, pawal2, pakhir2, user_gen, pmatauang, prate, pdesdigit);
    -- Ambil saldo awal neraca untuk setiap akun
    CREATE TEMP TABLE IF NOT EXISTS saldo_awal_temp AS 
    SELECT kodeacc,  
		rdebet - rkredit AS saldo_awal,
        kelompok, 
        usergen
    FROM tbl_acctmpns
    WHERE usergen = user_gen;

    -- Hitung saldo akhir neraca untuk periode bulan berjalan
    PERFORM "proseslap_ns"(saawal, saakhir1, pawal1, pakhir1, user_gen, pmatauang, prate, pdesdigit);
	-- input kelompok operasional penambahan
	INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES ('Operasional', 0, 'HD', 'ARUS KAS DARI KEGIATAN OPERASIONAL', 0, 1, user_gen);
	-- Ambil saldo akhir neraca untuk setiap akun
	sTotalOpTam := sTotalOpTam + sLabaRugi;
    FOR sKodeAcc, sKelompok IN SELECT kodeacc, kelompok FROM tbl_acctmpns WHERE usergen = user_gen AND (kelompok IN('1', '2')) LOOP
        -- Ambil saldo awal dari tabel sementara
        SELECT saldo_awal INTO dSaldoAwal 
        FROM saldo_awal_temp 
        WHERE kodeacc = sKodeAcc;

        -- Ambil saldo akhir
        SELECT rdebet - rkredit INTO dSaldoAkhir 
        FROM tbl_acctmpns 
        WHERE kodeacc = sKodeAcc AND usergen = user_gen;

        -- Hitung selisih neraca
        dSelisih := COALESCE(dSaldoAkhir, 0) - COALESCE(dSaldoAwal, 0);
		dSelisih := dSelisih * -1;

        -- Tentukan tipe akun, subpos, nama akun, dan urutan
        SELECT kodeacc, namaacc, parentacc, aktivitas INTO sKodeAcc, sNamaAcc, sParentAcc, sAktivitas 
        FROM tbl_perkiraan 
        WHERE kodeacc = sKodeAcc;
        sortRep := sortRep + 1;

        -- Simpan hasil selisih neraca menggunakan fungsi acc_genrep_posl
		IF dSelisih != 0 AND sAktivitas = 'Operasional' AND sParentAcc != '1-1100' THEN
			sTotalOpTam := sTotalOpTam + dSelisih;		
			IF dSelisih > 0 THEN
				sKeterangan := 'KENAIKAN ' || sNamaAcc;
			ELSE
				sKeterangan := 'PENURUNAN ' || sNamaAcc;
			END IF;
			PERFORM "acc_genrep_posl"(3, sKodeAcc, '', sNamaAcc, dSelisih, sortRep, user_gen);
		END IF;
    END LOOP;
	sortRep := sortRep + 1;
	INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES ('Total', sortRep, 'TH', 'Total', sTotalOpTam, 3, user_gen);
		
	-- input kelompok investasi
	sortRep := sortRep + 1;
	INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES ('Operasional', sortRep, 'HD', 'ARUS KAS DARI KEGIATAN INVESTASI', 0, 1, user_gen);
	-- Ambil saldo akhir neraca untuk setiap akun
    FOR sKodeAcc, sKelompok IN SELECT kodeacc, kelompok FROM tbl_acctmpns WHERE usergen = user_gen AND (kelompok IN('1', '2')) LOOP
        -- Ambil saldo awal dari tabel sementara
        SELECT saldo_awal INTO dSaldoAwal 
        FROM saldo_awal_temp 
        WHERE kodeacc = sKodeAcc;

        -- Ambil saldo akhir
        SELECT rdebet - rkredit INTO dSaldoAkhir 
        FROM tbl_acctmpns 
        WHERE kodeacc = sKodeAcc AND usergen = user_gen;

        -- Hitung selisih neraca
        dSelisih := COALESCE(dSaldoAkhir,0) - COALESCE(dSaldoAwal,0);
		dSelisih := dSelisih * -1;

        -- Tentukan tipe akun, subpos, nama akun, dan urutan
        SELECT kodeacc, namaacc, parentacc, aktivitas INTO sKodeAcc, sNamaAcc, sParentAcc, sAktivitas 
        FROM tbl_perkiraan 
        WHERE kodeacc = sKodeAcc;
        sortRep := sortRep + 1;

        -- Simpan hasil selisih neraca menggunakan fungsi acc_genrep_posl
		IF dSelisih != 0 AND sAktivitas = 'Investasi' AND sParentAcc != '1-1100' THEN
			sTotalInvesTam := sTotalInvesTam + dSelisih;
			IF dSelisih > 0 THEN
				sKeterangan := 'KENAIKAN ' || sNamaAcc;
			ELSE
				sKeterangan := 'PENURUNAN ' || sNamaAcc;
			END IF;
			PERFORM "acc_genrep_posl"(3, sKodeAcc, '', sNamaAcc, dSelisih, sortRep, user_gen);
		END IF;
    END LOOP;
	sortRep := sortRep + 1;
	INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES ('Total', sortRep, 'TH', 'Total', sTotalInvesTam, 3, user_gen);
		
	-- input kelompok pendanaan
	sortRep := sortRep + 1;
	INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES ('Pendanaan', sortRep, 'HD', 'ARUS KAS DARI KEGIATAN PENDANAAN', 0, 1, user_gen);
	-- Ambil saldo akhir neraca untuk setiap akun
    FOR sKodeAcc, sKelompok IN SELECT kodeacc, kelompok FROM tbl_acctmpns WHERE usergen = user_gen AND (kelompok IN('1', '2')) LOOP
        -- Ambil saldo awal dari tabel sementara
        SELECT saldo_awal INTO dSaldoAwal 
        FROM saldo_awal_temp 
        WHERE kodeacc = sKodeAcc;

        -- Ambil saldo akhir
        SELECT rdebet - rkredit INTO dSaldoAkhir 
        FROM tbl_acctmpns 
        WHERE kodeacc = sKodeAcc AND usergen = user_gen;

        -- Hitung selisih neraca
        dSelisih := COALESCE(dSaldoAkhir, 0) - COALESCE(dSaldoAwal, 0);
		dSelisih := dSelisih * -1;

        -- Tentukan tipe akun, subpos, nama akun, dan urutan
        SELECT kodeacc, namaacc, parentacc, aktivitas INTO sKodeAcc, sNamaAcc, sParentAcc, sAktivitas
        FROM tbl_perkiraan 
        WHERE kodeacc = sKodeAcc;
        sortRep := sortRep + 1;

        -- Simpan hasil selisih neraca menggunakan fungsi acc_genrep_posl
		IF dSelisih != 0 AND sAktivitas = 'Pendanaan' AND sParentAcc != '1-1100' THEN
			sTotalPendanaanTam := sTotalPendanaanTam + dSelisih;
			IF dSelisih > 0 THEN
				sKeterangan := 'KENAIKAN ' || sNamaAcc;
			ELSE
				sKeterangan := 'PENURUNAN ' || sNamaAcc;
			END IF;
			PERFORM "acc_genrep_posl"(3, sKodeAcc, '', sNamaAcc, dSelisih, sortRep, user_gen);
		END IF;
    END LOOP;
	sortRep := sortRep + 1;
	INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub3, nilai, setsub, usergen) VALUES ('Total', sortRep, 'TH', 'Total', sTotalPendanaanTam, 3, user_gen);
	
		
	-- saldo kas periode sebelumnya
	FOR sKodeAcc, sKelompok IN SELECT kodeacc, kelompok FROM saldo_awal_temp WHERE usergen = user_gen AND kelompok = '1' LOOP
		-- Tentukan tipe akun, subpos, nama akun, dan urutan
		SELECT kodeacc, namaacc, parentacc INTO sKodeAcc, sNamaAcc, sParentAcc 
        FROM tbl_perkiraan 
        WHERE kodeacc = sKodeAcc;
		
		IF sParentAcc = '1-1100' THEN
			SELECT saldo_awal INTO dSaldoAwal
			FROM saldo_awal_temp
			WHERE kodeacc = sKodeAcc;
					
			sKasPeriodeBefore := sKasPeriodeBefore + dSaldoAwal;
		END IF;
	END LOOP;
		
	-- saldo kas periode bulan berjalan
	FOR sKodeAcc, sKelompok IN SELECT kodeacc, kelompok FROM tbl_acctmpns WHERE usergen = user_gen AND kelompok = '1' LOOP
		SELECT kodeacc, namaacc, parentacc INTO sKodeAcc, sNamaAcc, sParentAcc
		FROM tbl_perkiraan
		WHERE kodeacc = sKodeAcc;			
		
		IF sParentAcc = '1-1100' THEN
			SELECT rdebet-rkredit INTO dSaldoAkhir
			FROM tbl_acctmpns
			WHERE kodeacc = sKodeAcc AND usergen = user_gen;
					
			sKasPeriodeNow := sKasPeriodeNow + dSaldoAkhir;
		END IF;
	END LOOP;
		
	-- total akhir --
	IF sKasPeriodeBefore > 0 THEN
		sBersih := sTotalOpTam + sTotalInvesTam + sTotalPendanaanTam;
		IF sBersih > 0 THEN
			sKeterangan := 'KENAIKAN KAS BERSIH';
		ELSE
			sKeterangan := 'PENURUNAN KAS BERSIH';
		END IF;
			
		sortRep := sortRep + 1;
		INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES ('Kas Bersih', sortRep, 'TH', sKeterangan, sBersih, 1, user_gen);
	END IF;
	
	sortRep := sortRep + 1;
	INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES('SALDO AWAL KAS/SETARA KAS', sortRep, 'TH', 'SALDO AWAL KAS/SETARA KAS', COALESCE(sKasPeriodeBefore, 0), 1, user_gen);
	sortRep := sortRep + 1;
	INSERT INTO tbl_acc_tmplrnr(kodeacc, urut, tipeacc, sub1, nilai, setsub, usergen) VALUES ('SALDO AKHIR KAS/SETARA KAS', sortRep, 'TH', 'SALDO AKHIR KAS/SETARA KAS', COALESCE(sKasPeriodeNow, 0), 1, user_gen);
		
    -- Hapus tabel sementara
    DROP TABLE IF EXISTS saldo_awal_temp;

    RETURN dSelisih;
END

$$;


ALTER FUNCTION public.acc_genrep_neraca_selisih(saawal timestamp without time zone, saakhir1 timestamp without time zone, saakhir2 timestamp without time zone, pawal1 timestamp without time zone, pakhir1 timestamp without time zone, pawal2 timestamp without time zone, pakhir2 timestamp without time zone, user_gen character varying, pmatauang character varying, prate numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: acc_genrep_posl(numeric, character varying, character varying, character varying, numeric, integer, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION acc_genrep_posl(subpos numeric, skodeacc character varying, stipe character varying, snamacc character varying, dnilai numeric, isort integer, user_gen character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
    
BEGIN

	IF (subPos=1) THEN
		INSERT INTO tbl_acc_tmplrnr(kodeacc,tipeacc,sub1,nilai,urut,setsub,usergen) VALUES (skodeacc,stipe,snamacc,dnilai,isort,subPos,user_gen);
	ELSEIF (subPos=2) THEN
		INSERT INTO tbl_acc_tmplrnr(kodeacc,tipeacc,sub2,nilai,urut,setsub,usergen) VALUES (skodeacc,stipe,snamacc,dnilai,isort,subPos,user_gen);
	ELSEIF (subPos=3) THEN
		INSERT INTO tbl_acc_tmplrnr(kodeacc,tipeacc,sub3,nilai,urut,setsub,usergen) VALUES (skodeacc,stipe,snamacc,dnilai,isort,subPos,user_gen);
	ELSEIF (subPos=4) THEN
		INSERT INTO tbl_acc_tmplrnr(kodeacc,tipeacc,sub4,nilai,urut,setsub,usergen) VALUES (skodeacc,stipe,snamacc,dnilai,isort,subPos,user_gen);
	ELSEIF (subPos=5) THEN
		INSERT INTO tbl_acc_tmplrnr(kodeacc,tipeacc,sub5,nilai,urut,setsub,usergen) VALUES (skodeacc,stipe,snamacc,dnilai,isort,subPos,user_gen);
	ELSEIF (subPos=6) THEN
		INSERT INTO tbl_acc_tmplrnr(kodeacc,tipeacc,sub6,nilai,urut,setsub,usergen) VALUES (skodeacc,stipe,snamacc,dnilai,isort,subPos,user_gen);
	END IF;

	return 0;

END;
$$;


ALTER FUNCTION public.acc_genrep_posl(subpos numeric, skodeacc character varying, stipe character varying, snamacc character varying, dnilai numeric, isort integer, user_gen character varying) OWNER TO sysi5adm;

--
-- Name: acc_posisi_debet(numeric, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION acc_posisi_debet(nilai numeric, posisi character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
    DECLARE dnilai NUMERIC;
    
BEGIN

	dnilai = 0;
	
	IF (posisi = 'D') THEN
		dnilai = nilai;
	ELSE
		dnilai = 0;
	END IF;
	
	RETURN dnilai;

END;
$$;


ALTER FUNCTION public.acc_posisi_debet(nilai numeric, posisi character varying) OWNER TO sysi5adm;

--
-- Name: acc_posisi_kredit(numeric, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION acc_posisi_kredit(nilai numeric, posisi character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
    DECLARE dnilai NUMERIC;
    
BEGIN

	dnilai = 0;
	
	IF (posisi = 'K') THEN
		dnilai = nilai;
	ELSE
		dnilai = 0;
	END IF;
	
	RETURN dnilai;

END;
$$;


ALTER FUNCTION public.acc_posisi_kredit(nilai numeric, posisi character varying) OWNER TO sysi5adm;

--
-- Name: acc_posisi_nc_debet(numeric, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION acc_posisi_nc_debet(saldo numeric, kelompok character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
    DECLARE dsaldo NUMERIC;
    
BEGIN

	dsaldo = 0;
	
	IF (kelompok = '1') THEN -- AKTIVA --
		dsaldo = saldo;
	ELSEIF (kelompok = '2') THEN -- KEWAJIBAN --
		dsaldo = 0;
	ELSEIF (kelompok = '3') THEN -- MODAL --
		dsaldo = 0;
	ELSEIF (kelompok = '4') THEN -- PENDAPATAN --
		dsaldo = 0;
	ELSEIF (kelompok = '5') THEN -- HPP --
		dsaldo = saldo;
	ELSEIF (kelompok = '6') THEN -- BIAYA --
		dsaldo = saldo;
	ELSEIF (kelompok = '7') THEN -- PENDAPATAN LAIN --
		dsaldo = 0;
	ELSEIF (kelompok = '8') THEN -- BIAYA LAIN --
		dsaldo = saldo;
	END IF;
	
	RETURN dsaldo;

END;
$$;


ALTER FUNCTION public.acc_posisi_nc_debet(saldo numeric, kelompok character varying) OWNER TO sysi5adm;

--
-- Name: acc_posisi_nc_kredit(numeric, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION acc_posisi_nc_kredit(saldo numeric, kelompok character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
    DECLARE dsaldo NUMERIC;
    
BEGIN

	dsaldo = 0;
	
	IF (kelompok = '1') THEN -- AKTIVA --
		dsaldo = 0;
	ELSEIF (kelompok = '2') THEN -- KEWAJIBAN --
		dsaldo = saldo;		
	ELSEIF (kelompok = '3') THEN -- MODAL --
		dsaldo = saldo;		
	ELSEIF (kelompok = '4') THEN -- PENDAPATAN --
		dsaldo = saldo;		
	ELSEIF (kelompok = '5') THEN -- HPP --
		dsaldo = 0;
	ELSEIF (kelompok = '6') THEN -- BIAYA --
		dsaldo = 0;
	ELSEIF (kelompok = '7') THEN -- PENDAPATAN LAIN --
		dsaldo = saldo;		
	ELSEIF (kelompok = '8') THEN -- BIAYA LAIN --
		dsaldo = 0;
	END IF;
	
	RETURN dsaldo;

END;
$$;


ALTER FUNCTION public.acc_posisi_nc_kredit(saldo numeric, kelompok character varying) OWNER TO sysi5adm;

--
-- Name: acc_posisisaldo(numeric, numeric, numeric, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION acc_posisisaldo(debet numeric, kredit numeric, saldo numeric, kelompok character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
    DECLARE dsaldo NUMERIC;
BEGIN

	dsaldo = saldo;
	
	IF (kelompok = '1') THEN -- AKTIVA --
		IF (debet > 0) THEN
			dsaldo = dsaldo + debet;
		ELSE
			dsaldo = dsaldo - kredit;
		END IF;
	ELSEIF (kelompok = '2') THEN -- KEWAJIBAN --
		IF (debet > 0) THEN
			dsaldo = dsaldo - debet;
		ELSE
			dsaldo = dsaldo + kredit;
		END IF;
	ELSEIF (kelompok = '3') THEN -- MODAL --
		IF (debet > 0) THEN
			dsaldo = dsaldo - debet;
		ELSE
			dsaldo = dsaldo + kredit;
		END IF;
	ELSEIF (kelompok = '4') THEN -- PENDAPATAN --
		IF (debet > 0) THEN
			dsaldo = dsaldo - debet;
		ELSE
			dsaldo = dsaldo + kredit;
		END IF;
	ELSEIF (kelompok = '5') THEN -- HPP --
		IF (debet > 0) THEN
			dsaldo = dsaldo + debet;
		ELSE
			dsaldo = dsaldo - kredit;
		END IF;
	ELSEIF (kelompok = '6') THEN -- BIAYA --
		IF (debet > 0) THEN
			dsaldo = dsaldo + debet;
		ELSE
			dsaldo = dsaldo - kredit;
		END IF;
	ELSEIF (kelompok = '7') THEN -- PENDAPATAN LAIN --
		IF (debet > 0) THEN
			dsaldo = dsaldo - debet;
		ELSE
			dsaldo = dsaldo + kredit;
		END IF;
	ELSEIF (kelompok = '8') THEN -- BIAYA LAIN --
		IF (debet > 0) THEN
			dsaldo = dsaldo + debet;
		ELSE
			dsaldo = dsaldo - kredit;
		END IF;
	END IF;
	
RETURN dsaldo;
END;
$$;


ALTER FUNCTION public.acc_posisisaldo(debet numeric, kredit numeric, saldo numeric, kelompok character varying) OWNER TO sysi5adm;

--
-- Name: acc_repcurr(character varying, character varying, numeric, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION acc_repcurr(mu_jur character varying, mu_showrep character varying, jur_rate numeric, curr_rate numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
    DECLARE dhasil NUMERIC;
    DECLARE localmu VARCHAR(50);
BEGIN
	--localmu = getlocalmu();
	
	IF (mu_jur = mu_showrep) THEN
		dhasil = jur_rate;
	ELSE
		dhasil = curr_rate;
	END IF;
	
RETURN dhasil;
END;
$$;


ALTER FUNCTION public.acc_repcurr(mu_jur character varying, mu_showrep character varying, jur_rate numeric, curr_rate numeric) OWNER TO sysi5adm;

--
-- Name: datefrmt(timestamp without time zone); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION datefrmt(date_time timestamp without time zone) RETURNS character varying
    LANGUAGE plpgsql
    AS $$
DECLARE
  newFormat VARCHAR(50);
BEGIN
    
    newFormat = to_char(date_time, 'YYYY-MM-DD' || '"T"' || 'HH24:MI');
    
    
    RETURN newFormat;
END;

 $$;


ALTER FUNCTION public.datefrmt(date_time timestamp without time zone) OWNER TO sysi5adm;

--
-- Name: div_value(numeric, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION div_value(v1 numeric, v2 numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
    DECLARE dhasil NUMERIC;
BEGIN

	BEGIN
	
		--dhasil = ROUND(v1 / v2, PDesDigit);
		-- hapus 8.10.12
		dhasil = v1 / v2;
		
	EXCEPTION
	WHEN division_by_zero THEN
		dhasil = 0;
	END;
	
RETURN dhasil;
END;
$$;


ALTER FUNCTION public.div_value(v1 numeric, v2 numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: f_carabayar(character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION f_carabayar(carabayar character varying) RETURNS character varying
    LANGUAGE plpgsql
    AS $$ 
DECLARE sInfo VARCHAR(50); 
BEGIN 

	IF (carabayar = 'TN') THEN 
		sInfo = 'Tunai'; 
	ELSEIF (carabayar = 'CKBG') THEN 
		sInfo = 'Cek/BG'; 
	ELSEIF (carabayar = 'DP') THEN 
		sInfo = 'Deposit'; 
	END IF; 

	RETURN sInfo; 

END; $$;


ALTER FUNCTION public.f_carabayar(carabayar character varying) OWNER TO sysi5adm;

--
-- Name: first_element(anyarray); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION first_element(anyarray) RETURNS anyelement
    LANGUAGE sql IMMUTABLE
    AS $_$ SELECT ($1)[1] ; $_$;


ALTER FUNCTION public.first_element(anyarray) OWNER TO sysi5adm;

--
-- Name: first_element_state(anyarray, anyelement); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION first_element_state(anyarray, anyelement) RETURNS anyarray
    LANGUAGE sql IMMUTABLE
    AS $_$ SELECT CASE WHEN array_upper($1,1) IS NULL THEN array_append($1,$2) ELSE $1 END; $_$;


ALTER FUNCTION public.first_element_state(anyarray, anyelement) OWNER TO sysi5adm;

--
-- Name: fx_hpp_ik(character varying, character varying, character varying, character varying, numeric, character varying, boolean, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION fx_hpp_ik(pidetail character varying, pnotrs character varying, pkantor character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pcekstok boolean, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE   

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC;
  dstokakhir NUMERIC;
  dhppdasarakhir NUMERIC;

 
BEGIN

	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;
	
	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;
	
	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	dstokakhir = dstokakhir - djmldasar;


	--RAISE 'TOTPERITEM % , DHPPDASARAKHIR % , DJMLDASAR %', totperitem , dhppdasarakhir , djmldasar;
	IF (pcekstok = true) THEN

		IF (dstokakhir < 0) THEN
			RAISE 'FXIK. Maaf stok item % tidak mencukupi, silahkan tambah stok sebelum melakukan penjualan.', pkodeitem;
		END IF;	
	END IF;

	
	UPDATE tbl_itemstok SET stok = dstokakhir
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	--IK--
	UPDATE tbl_ikdt SET hppdasar = dhppdasarakhir 
	WHERE iddetail = pidetail AND notransaksi = pnotrs;

	--TKT--
	UPDATE tbl_itktdt SET hppdasar = dhppdasarakhir
	WHERE jenis = 'OUT' AND iddetail = pidetail AND notransaksi = pnotrs;

	--OPNAME--
	UPDATE tbl_itemopname SET hppdasar = dhppdasarakhir
	WHERE iddetail = pidetail AND jmlselisih < 0;

	--RAKIT--
	UPDATE tbl_ikrakitan SET hppdasar = dhppdasarakhir 
	WHERE iddetail = pidetail AND pkodeitem = pkodeitem ; 


	--RAISE 'dhppakhir % ', dhppdasarakhir;
		
	RETURN dhppdasarakhir;
	
END;
$$;


ALTER FUNCTION public.fx_hpp_ik(pidetail character varying, pnotrs character varying, pkantor character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pcekstok boolean, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: fx_hpp_ik_del(character varying, character varying, character varying, character varying, numeric, character varying, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION fx_hpp_ik_del(pidetail character varying, pnotrs character varying, pkantor character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, phppdasar numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE   

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC;
  dstokakhir NUMERIC;
  dhppdasarakhir NUMERIC;
  dtothppakhir NUMERIC;
  dtrstothpp NUMERIC;

  dnew_stok NUMERIC;
  dnew_hpp NUMERIC;
  dnew_totalhpp NUMERIC;
 
BEGIN

	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;
	
	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;
	
	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	dtrstothpp  = djmldasar * phppdasar;	
	dtothppakhir = dstokakhir * dhppdasarakhir;
		
	dnew_stok = dstokakhir + djmldasar;	
	dnew_totalhpp = dtrstothpp + dtothppakhir;
	dnew_hpp = div_value(dnew_totalhpp, dnew_stok, pdesdigit);

	
	UPDATE tbl_itemstok SET stok = dnew_stok, hppdasar = dnew_hpp
	WHERE kodeitem = pkodeitem AND kantor = pkantor;
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.fx_hpp_ik_del(pidetail character varying, pnotrs character varying, pkantor character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, phppdasar numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: fx_hpp_ik_del_for_retur(character varying, character varying, character varying, numeric, character varying, numeric, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION fx_hpp_ik_del_for_retur(pnotrsout character varying, pkantor character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, ppotitem numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE   

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC;
  dtotalhpp NUMERIC;
  dhargahppdasar NUMERIC;
  dstokakhir NUMERIC;
  dhppdasarakhir NUMERIC;
  dhpptotakhir NUMERIC;
  dtmpjml NUMERIC;

  dstokretur NUMERIC;	
  dhppdasarout NUMERIC;
  
BEGIN

	--Note: 08/11/17||ugi|| fungsi baru untuk retur penjualan dan konsi out--
	--cek jmlretur & hpp--
	SELECT COALESCE(jmlretur, 0), COALESCE(hppdasar, 0) INTO dstokretur, dhppdasarout
	FROM tbl_ikdt 
	WHERE kodeitem = pkodeitem AND notransaksi = pnotrsout;
	
	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;
	
	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;

	IF (dhppdasarout ISNULL) THEN
		dhppdasarout = 0;
	END IF;

	IF (dstokretur ISNULL) THEN
		dstokretur = 0;
	END IF;
	
	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	dhrgdasar = div_value(dhppdasarout, dkonversi, pdesdigit);

	dhppdasarakhir = dhppdasarakhir * dstokakhir;

	dtotalhpp = djmldasar * dhrgdasar;

	dhpptotakhir = dhppdasarakhir - dtotalhpp;
	dstokakhir = dstokakhir - djmldasar;
	--dstokretur = dstokretur + djmldasar;
	dstokretur = dstokretur - djmldasar;

	--RAISE 'dstokretur % , jmldasar % , notrsretur % ', dstokretur, djmldasar ,pnotrsout;
	
	dhppdasarakhir = div_value(dhpptotakhir, dstokakhir, pdesdigit);
	
	UPDATE tbl_itemstok SET stok = dstokakhir, hppdasar = dhppdasarakhir
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	--memperbaharui jumlah retur--
	UPDATE tbl_ikdt SET jmlretur = dstokretur
	WHERE kodeitem = pkodeitem AND notransaksi = pnotrsout;

	--RAISE 'dstokretur %', dstokretur;
	
		
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.fx_hpp_ik_del_for_retur(pnotrsout character varying, pkantor character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, ppotitem numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: fx_hpp_ik_for_retur(character varying, character varying, character varying, character varying, timestamp without time zone, character varying, character varying, numeric, character varying, boolean, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION fx_hpp_ik_for_retur(pidetail character varying, pnotrs character varying, pnotrsout character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pcekstok boolean, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  dhargahppdasar NUMERIC;
  dstokakhir NUMERIC;
  dhppdasarakhir NUMERIC;
  dhpptotakhir NUMERIC;
  dtmpjml NUMERIC;
  bstoknull BOOLEAN;

  dstokretur NUMERIC;	
  dhppdasarout NUMERIC;
  dtmpstokretur NUMERIC;
  djumlah NUMERIC;

  
BEGIN

	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;

	--Note: 08/11/17||ugi|| fungsi baru untuk retur penjualan dan konsi out--
	--cek jmlretur & hpp--
	SELECT COALESCE(jmlretur, 0),COALESCE(jumlah, 0), COALESCE(hppdasar, 0) INTO dstokretur, djumlah, dhppdasarout
	FROM tbl_ikdt 
	WHERE kodeitem = pkodeitem AND notransaksi = pnotrsout;

	--cek stok akhir--
	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	djumlah = dkonversi * djumlah;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;

	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;
	
	IF (dhppdasarout ISNULL) THEN
		dhppdasarout = 0;
	END IF;

	IF (dstokretur ISNULL) THEN
		dstokretur = 0;
	END IF;

	dhpptotakhir = (dhppdasarakhir * dstokakhir) + (dhppdasarout * pjumlah);
	dstokakhir = dstokakhir + djmldasar;
	dstokretur = dstokretur + djmldasar;
	--dtmpstokretur = djumlah - dstokretur;
	dhargahppdasar = div_value(dhpptotakhir, dstokakhir, pdesdigit);

	IF (pcekstok = true) THEN

		IF (djumlah < dstokretur) THEN
			RAISE 'FXIK. Maaf Item : % tidak cukup untuk di retur.', pkodeitem;
		END IF;	
	END IF;


	--IK--
	UPDATE tbl_ikdt SET hppdasar = dhppdasarout
	WHERE iddetail = pidetail;

	--memperbaharui jumlah retur--
	UPDATE tbl_ikdt SET jmlretur = dstokretur
	WHERE kodeitem = pkodeitem AND notransaksi = pnotrsout;


	UPDATE tbl_itemstok SET stok = dstokakhir, hppdasar = dhargahppdasar
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.fx_hpp_ik_for_retur(pidetail character varying, pnotrs character varying, pnotrsout character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pcekstok boolean, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: fx_hpp_ik_trf(character varying, character varying, character varying, character varying, character varying, numeric, character varying, boolean, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION fx_hpp_ik_trf(pidetail character varying, pnotrs character varying, pkantor character varying, pkantort character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pcekstok boolean, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE   

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC;
  dstokakhir NUMERIC;
  dstokakhirt NUMERIC;
  dhppdasarakhir NUMERIC;
  dhppdasarakhirt NUMERIC;
  bstoknull BOOLEAN;
 
BEGIN

	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhirt, dhppdasarakhirt
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pkantort;

	IF (dstokakhirt ISNULL) THEN
		dstokakhirt = 0;
		bstoknull = true;
	ELSE	
		bstoknull = false;
	END IF;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;
	
	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;
	
	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	dstokakhir = dstokakhir - djmldasar;
	dstokakhirt = dstokakhirt + djmldasar;
	
	IF (pcekstok = true) THEN

		IF (dstokakhir < 0) THEN
			RAISE 'FXIK. Maaf stok item % tidak mencukupi, silahkan tambah stok sebelum melakukan penjualan.', pkodeitem;
		END IF;	
	END IF;
		
	UPDATE tbl_itemstok SET stok = dstokakhir
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	--TRANSFER--
	UPDATE tbl_itrdt SET hppdasar = dhppdasarakhir
	WHERE iddetail = pidetail AND notransaksi = pnotrs;

	IF (bstoknull) THEN
		INSERT INTO tbl_itemstok(kodeitem, kantor, stok, hppdasar) VALUES
		(pkodeitem, pkantort, dstokakhirt, dhppdasarakhir);
	ELSE
		UPDATE tbl_itemstok SET stok = dstokakhirt, hppdasar = dhppdasarakhir
		WHERE kodeitem = pkodeitem AND kantor = pkantort;
	END IF;
		
	RETURN dhppdasarakhir;
	
END;
$$;


ALTER FUNCTION public.fx_hpp_ik_trf(pidetail character varying, pnotrs character varying, pkantor character varying, pkantort character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pcekstok boolean, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: fx_hpp_ik_upd(character varying, character varying, character varying, character varying, numeric, character varying, numeric, character varying, numeric, character varying, integer, boolean); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION fx_hpp_ik_upd(pidetail character varying, pnotrs character varying, pkodeitem character varying, pold_kantor character varying, pold_jumlah numeric, pold_satuan character varying, pold_hppdasar numeric, pnew_kantor character varying, pnew_jumlah numeric, pnew_satuan character varying, pdesdigit integer, pcekstok boolean) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE   

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC;
  dstokakhir NUMERIC;
  dhppdasarakhir NUMERIC;
  dtothppakhir NUMERIC;
  dtrstothpp NUMERIC;

  dnew_stok NUMERIC;
  dnew_hpp NUMERIC;
  dnew_totalhpp NUMERIC;
 
BEGIN
	
	-----------------------
	-- kembalikan dahulu --
	-----------------------
	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pold_kantor;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;
	
	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;
	

	

	dkonversi = getjumlahsatuan(pkodeitem, pold_satuan);
	djmldasar = dkonversi * pold_jumlah;
	dtrstothpp  = djmldasar * pold_hppdasar;	
	dtothppakhir = dstokakhir * dhppdasarakhir;
		
	

	dnew_stok = dstokakhir + djmldasar;	
	dnew_totalhpp = dtrstothpp + dtothppakhir;
	dnew_hpp = div_value(dnew_totalhpp, dnew_stok, pdesdigit);
	
	UPDATE tbl_itemstok SET stok = dnew_stok, hppdasar = dnew_hpp
	WHERE kodeitem = pkodeitem AND kantor = pold_kantor;
	
	
	------------------------------------------------------
	-- masukankembali, cek ke stok untuk memastian saja --
	------------------------------------------------------
	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pold_kantor;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;
	
	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;

	dkonversi = getjumlahsatuan(pkodeitem, pnew_satuan);
	djmldasar = dkonversi * pnew_jumlah;
	
		
	dnew_stok = dstokakhir - djmldasar;	
	
	IF (pcekstok = true) THEN

		IF (dnew_stok < 0) THEN
			RAISE 'FXIK. Maaf stok item % tidak mencukupi, silahkan tambah stok sebelum melakukan penjualan.', pkodeitem;
		END IF;	
	END IF;

	UPDATE tbl_itemstok SET stok = dnew_stok
	WHERE kodeitem = pkodeitem AND kantor = pnew_kantor;
	
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.fx_hpp_ik_upd(pidetail character varying, pnotrs character varying, pkodeitem character varying, pold_kantor character varying, pold_jumlah numeric, pold_satuan character varying, pold_hppdasar numeric, pnew_kantor character varying, pnew_jumlah numeric, pnew_satuan character varying, pdesdigit integer, pcekstok boolean) OWNER TO sysi5adm;

--
-- Name: fx_hpp_ik_upd_for_retur(character varying, character varying, character varying, character varying, character varying, numeric, character varying, numeric, character varying, numeric, character varying, numeric, integer, boolean); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION fx_hpp_ik_upd_for_retur(pidetail character varying, pnotrs character varying, pnotrsout character varying, pkodeitem character varying, pold_kantor character varying, pold_jumlah numeric, pold_satuan character varying, pold_potitem numeric, pnew_kantor character varying, pnew_jumlah numeric, pnew_satuan character varying, pnew_potitem numeric, pdesdigit integer, pcekstok boolean) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE   

  dold_jmldasar NUMERIC;
  dold_hargadasar NUMERIC;
  dold_konversi NUMERIC;	

  dnew_jmldasar NUMERIC;
  dnew_hargadasar NUMERIC;
  dnew_konversi NUMERIC;
  dnew_hargadasar_tmp NUMERIC;

  dtotalhpp NUMERIC;
  dhargahppdasar NUMERIC;
  dstokakhir NUMERIC;
  dhppdasarakhir NUMERIC;
  dhpptotakhir NUMERIC;

  dstokretur NUMERIC;	
  dhppdasarout NUMERIC;
  djumlah NUMERIC;
  
BEGIN
	-----------------------
	-- dikembalikan dulu --
	-----------------------
	--Note: 08/11/17||ugi|| fungsi baru untuk retur penjualan dan konsi out--
	--cek jmlretur & hpp--
	SELECT COALESCE(jmlretur, 0),COALESCE(jmlretur, 0), COALESCE(hppdasar, 0) INTO dstokretur  , djumlah , dhppdasarout
	FROM tbl_ikdt 
	WHERE kodeitem = pkodeitem AND iddetail = pnotrsout;
	
	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pold_kantor;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;
	
	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;

	IF (dhppdasarout ISNULL) THEN
		dhppdasarout = 0;
	END IF;

	IF (dstokretur ISNULL) THEN
		dstokretur = 0;
	END IF;

	dold_konversi = getjumlahsatuan(pkodeitem, pold_satuan);
	dold_jmldasar = dold_konversi * pold_jumlah;
	dold_hargadasar = div_value(dhppdasarout, dold_konversi, pdesdigit);

	dhppdasarakhir = dhppdasarakhir * dstokakhir;
	dtotalhpp = dold_jmldasar * dold_hargadasar;
	dhpptotakhir = dhppdasarakhir - dtotalhpp;
	dstokakhir = dstokakhir - dold_jmldasar;
	dstokretur = dstokretur - dold_jmldasar;
	dhppdasarakhir = div_value(dhpptotakhir, dstokakhir, pdesdigit);
	
	UPDATE tbl_itemstok SET stok = dstokakhir, hppdasar = dhppdasarakhir
	WHERE kodeitem = pkodeitem AND kantor = pold_kantor;

	--memperbaharui jumlah retur--
	UPDATE tbl_ikdt SET jmlretur = dstokretur
	WHERE kodeitem = pkodeitem AND iddetail = pnotrsout;
	
	------------------------------
	-- tambah stok updatan baru --
	------------------------------

	--cek jmlretur & hpp--
	SELECT COALESCE(jmlretur, 0), COALESCE(hppdasar, 0) , COALESCE(jumlah, 0) INTO dstokretur, dhppdasarout , djumlah
	FROM tbl_ikdt 
	WHERE kodeitem = pkodeitem AND iddetail = pnotrsout;
	
	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pnew_kantor;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;
	
	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;

	IF (dhppdasarout ISNULL) THEN
		dhppdasarout = 0;
	END IF;

	IF (dstokretur ISNULL) THEN
		dstokretur = 0;
	END IF;

	dnew_konversi = getjumlahsatuan(pkodeitem, pnew_satuan);
	dnew_jmldasar = dnew_konversi * pnew_jumlah;
	dnew_hargadasar = div_value(dhppdasarout, dnew_konversi, pdesdigit);
	dnew_hargadasar_tmp = dnew_hargadasar;
	

	dhppdasarout = dhppdasarout * dnew_jmldasar;
	dhppdasarakhir = dhppdasarakhir * dstokakhir;

	dstokakhir = dstokakhir + dnew_jmldasar;
	dstokretur = dstokretur + dnew_jmldasar;
	dtotalhpp = dhppdasarakhir  + dhppdasarout;
			
	dhppdasarakhir = div_value(dtotalhpp,dstokakhir ,pdesdigit);
	
	IF (pcekstok = true) THEN

		IF (djumlah < dstokretur) THEN
			RAISE 'FXIK. Maaf Item : % tidak cukup untuk di retur.', pkodeitem;
		END IF;	
	END IF;

	--RAISE 'dstokretur % , djumlah % , pnotrsout % , dold % ', dstokretur ,djumlah , pnotrsout , dold_jmldasar;
	--memperbaharui jumlah retur--
	UPDATE tbl_ikdt SET jmlretur = dstokretur
	WHERE kodeitem = pkodeitem AND iddetail = pnotrsout;


	UPDATE tbl_itemstok SET stok = dstokakhir, hppdasar = dhppdasarakhir
	WHERE kodeitem = pkodeitem AND kantor = pnew_kantor;
		
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.fx_hpp_ik_upd_for_retur(pidetail character varying, pnotrs character varying, pnotrsout character varying, pkodeitem character varying, pold_kantor character varying, pold_jumlah numeric, pold_satuan character varying, pold_potitem numeric, pnew_kantor character varying, pnew_jumlah numeric, pnew_satuan character varying, pnew_potitem numeric, pdesdigit integer, pcekstok boolean) OWNER TO sysi5adm;

--
-- Name: fx_hpp_im(character varying, character varying, character varying, timestamp without time zone, character varying, character varying, numeric, character varying, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION fx_hpp_im(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  dhargahppdasar NUMERIC;
  dstokakhir NUMERIC;
  dhppdasarakhir NUMERIC;
  dhpptotakhir NUMERIC;
  dtmpjml NUMERIC;
  bstoknull BOOLEAN;
  
BEGIN

	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	dhrgdasar = div_value(pharga, dkonversi, pdesdigit);
	
	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
		bstoknull = true;
	ELSE	
		bstoknull = false;
	END IF;
	
	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;

	
	IF (dstokakhir < 0) THEN
		dstokakhir = dstokakhir + djmldasar;
		IF (dstokakhir > 0) THEN
			dhpptotakhir = (pharga * dstokakhir);
			dhargahppdasar = div_value(dhpptotakhir, dstokakhir, pdesdigit);
		ELSE
			dhargahppdasar = dhppdasarakhir;			
		END IF;
		
	ELSE	
		dhpptotakhir = (dhppdasarakhir * dstokakhir) + (pharga * pjumlah);
		dstokakhir = dstokakhir + djmldasar;
		dhargahppdasar = div_value(dhpptotakhir, dstokakhir, pdesdigit);
	END IF;

	
	--IM--
	UPDATE tbl_imdt SET hppdasar = dhargahppdasar
	WHERE iddetail = pidetail;

	--TKT--
	UPDATE tbl_itktdt SET hppdasar = dhargahppdasar
	WHERE jenis = 'IN' AND iddetail = pidetail AND notransaksi = pnotrs;

	--OPNAME--
	UPDATE tbl_itemopname SET hppdasar = dhargahppdasar
	WHERE iddetail = pidetail AND jmlselisih > 0;

	--SA--
	UPDATE tbl_item_sa SET hppdasar = dhargahppdasar
	WHERE iddetailtrs = pidetail;

	IF (bstoknull) THEN
		INSERT INTO tbl_itemstok(kodeitem, kantor, stok, hppdasar) VALUES
		(pkodeitem, pkantor, dstokakhir,dhargahppdasar);
	ELSE
		UPDATE tbl_itemstok SET stok = dstokakhir, hppdasar = dhargahppdasar
		WHERE kodeitem = pkodeitem AND kantor = pkantor;
	END IF;
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.fx_hpp_im(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: fx_hpp_im_del(character varying, character varying, numeric, character varying, numeric, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION fx_hpp_im_del(pkantor character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, ppotitem numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE   

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC;
  dtotalhpp NUMERIC;
  dhargahppdasar NUMERIC;
  dstokakhir NUMERIC;
  dhppdasarakhir NUMERIC;
  dhpptotakhir NUMERIC;
  dtmpjml NUMERIC;
  
BEGIN

	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;
	
	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;
	
	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	dhrgdasar = div_value(pharga, dkonversi, pdesdigit);

	dhppdasarakhir = dhppdasarakhir * dstokakhir;

	dtotalhpp = djmldasar * dhrgdasar;

	dhpptotakhir = dhppdasarakhir - dtotalhpp;
	dstokakhir = dstokakhir - djmldasar;
	
	dhppdasarakhir = div_value(dhpptotakhir, dstokakhir, pdesdigit);
	
	UPDATE tbl_itemstok SET stok = dstokakhir, hppdasar = dhppdasarakhir
	WHERE kodeitem = pkodeitem AND kantor = pkantor;
		
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.fx_hpp_im_del(pkantor character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, ppotitem numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: fx_hpp_im_del_for_retur(character varying, character varying, character varying, character varying, character varying, numeric, character varying, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION fx_hpp_im_del_for_retur(pidetail character varying, pnotrs character varying, pnotrsin character varying, pkantor character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE   

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC;
  dstokakhir NUMERIC;
  dhppdasarakhir NUMERIC;
  dtothppakhir NUMERIC;

  dstokretur NUMERIC;
  --dtothppin NUMERIC;
  dhargain NUMERIC;
  dtrstothppin NUMERIC;

  dnew_stok NUMERIC;

  dnew_stokretur NUMERIC;
  --dnew_hppin NUMERIC;
  --dnew_totalhppin NUMERIC;
  dnew_hpp NUMERIC;
  dnew_totalhppakhir NUMERIC;
 
BEGIN

	--cek stok bisa retur dan hpp dasar beli--
	SELECT COALESCE(jmlretur, 0), COALESCE(harga, 0) INTO dstokretur, dhargain
	FROM tbl_imdt
	WHERE kodeitem = pkodeitem AND notransaksi = pnotrsin;
	
	--cek stok akhir--
	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;
	
	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;

	IF (dstokretur ISNULL) THEN
		dstokretur = 0;
	END IF;
	
	IF (dhargain ISNULL) THEN
		dhargain = 0;
	END IF;
	
	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	dhrgdasar = div_value(dhargain, dkonversi, pdesdigit);
	
	dtrstothppin  = djmldasar * dhrgdasar;	
	dtothppakhir = dstokakhir * dhppdasarakhir; 
		
	dnew_stok = dstokakhir + djmldasar;	
	dnew_stokretur = dstokretur - djmldasar; --hit jml retur--	
	dnew_totalhppakhir = dtrstothppin + dtothppakhir;
	dnew_hpp = div_value(dnew_totalhppakhir, dnew_stok, pdesdigit); 
	
	
	UPDATE tbl_itemstok SET stok = dnew_stok, hppdasar = dnew_hpp
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	--memperbaharui jumlah retur--
	UPDATE tbl_imdt SET jmlretur = dnew_stokretur
	WHERE kodeitem = pkodeitem AND notransaksi = pnotrsin;
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.fx_hpp_im_del_for_retur(pidetail character varying, pnotrs character varying, pnotrsin character varying, pkantor character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: fx_hpp_im_for_retur(character varying, character varying, character varying, character varying, character varying, numeric, character varying, boolean, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION fx_hpp_im_for_retur(pidetail character varying, pnotrs character varying, pnotrsin character varying, pkantor character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pcekstok boolean, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE   

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC;
  dstokakhir NUMERIC;
  dstokretur NUMERIC;
  dhppdasarakhir NUMERIC;
  dhargain NUMERIC;

  djmlbeli NUMERIC;

  dhargahppdasar  NUMERIC;
  dhpptotakhir NUMERIC;
 
BEGIN
	--Note: 07/11/17||ugi|| fungsi baru untuk retur pembelian dan konsi in--
	--cek stok bisa retur dan hpp dasar beli--
	SELECT COALESCE(jumlah, 0), COALESCE(jmlretur, 0), COALESCE(harga, 0) INTO djmlbeli, dstokretur, dhargain
	FROM tbl_imdt
	WHERE kodeitem = pkodeitem AND notransaksi = pnotrsin;

	--cek stok akhir--
	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	IF (dstokretur ISNULL) THEN
		dstokretur = 0;
	END IF;
	
	IF (dhargain ISNULL) THEN
		dhargain = 0;
	END IF;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;

	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;
	
	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	dhrgdasar = div_value(dhargain, dkonversi, pdesdigit);

	dhpptotakhir = (dhppdasarakhir * dstokakhir) - (dhrgdasar * pjumlah); --*
	
	dstokretur = dstokretur + djmldasar; --hit sisa retur--
	dstokakhir = dstokakhir - djmldasar; --hit stok akhir--

	dhargahppdasar = div_value(dhpptotakhir, dstokakhir, pdesdigit); --*

	djmlbeli = dkonversi * djmlbeli;
	
	IF (pcekstok = true) THEN

		IF (dstokakhir < 0) THEN
			RAISE 'FXIK. Maaf stok item % tidak mencukupi, dikarenakan telah dikeluarkan.', pkodeitem;
		END IF;	

		IF (dstokretur > djmlbeli) THEN
			RAISE 'FXIK. Maaf Item : % tidak cukup untuk di retur.', pkodeitem;
		END IF;	
	END IF;

	
		
	UPDATE tbl_itemstok SET stok = dstokakhir, hppdasar = dhargahppdasar
	WHERE kodeitem = pkodeitem AND kantor = pkantor;

	--IM--
	UPDATE tbl_imdt SET hppdasar = dhargahppdasar
	WHERE iddetail = pidetail AND notransaksi = pnotrs;
	--memperbaharui jumlah retur--
	UPDATE tbl_imdt SET jmlretur = dstokretur
	WHERE kodeitem = pkodeitem AND notransaksi = pnotrsin;

		
	RETURN dhrgdasar; --ambil hppdasar beli--
	
END;
$$;


ALTER FUNCTION public.fx_hpp_im_for_retur(pidetail character varying, pnotrs character varying, pnotrsin character varying, pkantor character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pcekstok boolean, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: fx_hpp_im_upd(character varying, character varying, character varying, character varying, numeric, numeric, character varying, numeric, character varying, numeric, numeric, character varying, numeric, integer, boolean); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION fx_hpp_im_upd(pidetail character varying, pnotrs character varying, pkodeitem character varying, pold_kantor character varying, pold_jumlah numeric, pold_harga numeric, pold_satuan character varying, pold_potitem numeric, pnew_kantor character varying, pnew_jumlah numeric, pnew_harga numeric, pnew_satuan character varying, pnew_potitem numeric, pdesdigit integer, pcekstok boolean) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE   

  dold_jmldasar NUMERIC;
  dold_hargadasar NUMERIC;
  dold_konversi NUMERIC;	

  dnew_jmldasar NUMERIC;
  dnew_hargadasar NUMERIC;
  dnew_konversi NUMERIC;
  dnew_hargadasar_tmp NUMERIC;

  dtotalhpp NUMERIC;
  dhargahppdasar NUMERIC;
  dstokakhir NUMERIC;
  dhppdasarakhir NUMERIC;
  dhpptotakhir NUMERIC;
  
BEGIN
	-----------------------
	-- dikembalikan dulu --
	-----------------------

	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pold_kantor;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;
	
	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;

	dold_konversi = getjumlahsatuan(pkodeitem, pold_satuan);
	dold_jmldasar = dold_konversi * pold_jumlah;
	dold_hargadasar = div_value(pold_harga, dold_konversi, pdesdigit);

	dhppdasarakhir = dhppdasarakhir * dstokakhir;
	dtotalhpp = dold_jmldasar * dold_hargadasar;
	dhpptotakhir = dhppdasarakhir - dtotalhpp;
	dstokakhir = dstokakhir - dold_jmldasar;
	
	dhppdasarakhir = div_value(dhpptotakhir, dstokakhir, pdesdigit);
	
	UPDATE tbl_itemstok SET stok = dstokakhir, hppdasar = dhppdasarakhir
	WHERE kodeitem = pkodeitem AND kantor = pold_kantor;

	
	------------------------------
	-- tambah stok updatan baru --
	------------------------------
	
	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pnew_kantor;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;
	
	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;

	dnew_konversi = getjumlahsatuan(pkodeitem, pnew_satuan);
	dnew_jmldasar = dnew_konversi * pnew_jumlah;
	dnew_hargadasar = div_value(pnew_harga, dnew_konversi, pdesdigit);
	dnew_hargadasar_tmp = dnew_hargadasar;
	
	IF (dstokakhir < 0) THEN		
		
		dstokakhir = dstokakhir + dnew_jmldasar;
		dnew_hargadasar = dnew_hargadasar * dstokakhir;
		dtotalhpp = dnew_hargadasar;

		IF (dstokakhir > 0) THEN
			dhppdasarakhir = div_value(dtotalhpp, dstokakhir, pdesdigit);
		ELSEIF (dstokakhir = 0) THEN
			dhppdasarakhir = dnew_hargadasar_tmp;
		ELSE
			IF (pcekstok = true) THEN

				RAISE 'FXIM. Maaf anda mengubah stok item % melewati batas yang akan menyebabkan stok minus.', pkodeitem;
				
			END IF;
		END IF;

	ELSE
		
		dnew_hargadasar = dnew_hargadasar * dnew_jmldasar;
		dhppdasarakhir = dhppdasarakhir * dstokakhir;

		dstokakhir = dstokakhir + dnew_jmldasar;
		dtotalhpp = dhppdasarakhir  + dnew_hargadasar;
				
		dhppdasarakhir = div_value(dtotalhpp, dstokakhir, pdesdigit);
		
	END IF;


	UPDATE tbl_itemstok SET stok = dstokakhir, hppdasar = dhppdasarakhir
	WHERE kodeitem = pkodeitem AND kantor = pnew_kantor;
		
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.fx_hpp_im_upd(pidetail character varying, pnotrs character varying, pkodeitem character varying, pold_kantor character varying, pold_jumlah numeric, pold_harga numeric, pold_satuan character varying, pold_potitem numeric, pnew_kantor character varying, pnew_jumlah numeric, pnew_harga numeric, pnew_satuan character varying, pnew_potitem numeric, pdesdigit integer, pcekstok boolean) OWNER TO sysi5adm;

--
-- Name: fx_hpp_im_upd_for_retur(character varying, character varying, character varying, character varying, character varying, numeric, character varying, character varying, numeric, character varying, integer, boolean); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION fx_hpp_im_upd_for_retur(pidetail character varying, pnotrs character varying, pnotrsin character varying, pkodeitem character varying, pold_kantor character varying, pold_jumlah numeric, pold_satuan character varying, pnew_kantor character varying, pnew_jumlah numeric, pnew_satuan character varying, pdesdigit integer, pcekstok boolean) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE   

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC;
  dstokakhir NUMERIC;
  dstokretur NUMERIC;
  dhppdasarakhir NUMERIC;
  dhargain NUMERIC;
  dtothppakhir NUMERIC;
  dtrstothppin NUMERIC;

  dnew_stok NUMERIC;

  dnew_stokretur NUMERIC;
  --dnew_hppin NUMERIC;
  --dnew_totalhppin NUMERIC;

  dnew_hpp NUMERIC;
  dnew_totalhppakhir NUMERIC;

  djmlbeli NUMERIC;
  dhargahppdasar  NUMERIC;
  dhpptotakhir NUMERIC;
 
BEGIN
	--Note: 07/11/17||ugi|| fungsi baru untuk retur pembelian dan konsi in--
	-----------------------
	-- kembalikan dahulu --
	-----------------------

	--cek stok bisa retur dan hpp dasar beli--
	SELECT COALESCE(jmlretur, 0), COALESCE(harga, 0) INTO dstokretur, dhargain
	FROM tbl_imdt
	WHERE kodeitem = pkodeitem AND notransaksi = pnotrsin;

	--cek stok akhir--
	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pold_kantor;

	IF (dstokretur ISNULL) THEN
		dstokretur = 0;
	END IF;
	
	IF (dhargain ISNULL) THEN
		dhargain = 0;
	END IF;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;

	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;

	dkonversi = getjumlahsatuan(pkodeitem, pold_satuan);
	djmldasar = dkonversi * pold_jumlah;
	dhrgdasar = div_value(dhargain, dkonversi, pdesdigit);
	
	dtrstothppin  = djmldasar * dhrgdasar;	
	dtothppakhir = dstokakhir * dhppdasarakhir;
		
	

	dnew_stok = dstokakhir + djmldasar; --hit stok akhir--	
	dnew_stokretur = dstokretur - djmldasar; --hit jml retur--	
	dnew_totalhppakhir = dtrstothppin + dtothppakhir;
	dnew_hpp = div_value(dnew_totalhppakhir, dnew_stok, pdesdigit); 

	
	UPDATE tbl_itemstok SET stok = dnew_stok, hppdasar = dnew_hpp
	WHERE kodeitem = pkodeitem AND kantor = pold_kantor;

	

	--memperbaharui jumlah retur--
	UPDATE tbl_imdt SET jmlretur = dnew_stokretur
	WHERE kodeitem = pkodeitem AND notransaksi = pnotrsin;
	
	
	------------------------------------------------------
	-- masukankembali, cek ke stok untuk memastian saja --
	------------------------------------------------------
	--cek stok bisa retur dan hpp dasar beli--
	SELECT COALESCE(jumlah, 0), COALESCE(jmlretur, 0), COALESCE(harga, 0) INTO djmlbeli, dstokretur, dhargain
	FROM tbl_imdt
	WHERE kodeitem = pkodeitem AND notransaksi = pnotrsin;

	--cek stok akhir--
	SELECT COALESCE(stok, 0), COALESCE(hppdasar, 0) INTO dstokakhir, dhppdasarakhir
	FROM tbl_itemstok 
	WHERE kodeitem = pkodeitem AND kantor = pold_kantor;

	IF (dstokakhir ISNULL) THEN
		dstokakhir = 0;
	END IF;
	
	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;

	IF (dhargain ISNULL) THEN
		dhargain = 0;
	END IF;

	IF (dhppdasarakhir ISNULL) THEN
		dhppdasarakhir = 0;
	END IF;

	dkonversi = getjumlahsatuan(pkodeitem, pnew_satuan);
	djmldasar = dkonversi * pnew_jumlah;	
	dhrgdasar = div_value(dhargain, dkonversi, pdesdigit);

	dhpptotakhir = (dhppdasarakhir * dstokakhir) - (dhrgdasar * pnew_jumlah); --*
		
	dnew_stok = dstokakhir - djmldasar; --hit stok akhir--	 
	dnew_stokretur = dstokretur + djmldasar; --hit sisa retur--

	dhargahppdasar = div_value(dhpptotakhir, dnew_stok, pdesdigit); --*

	djmlbeli = dkonversi * djmlbeli;
	
	IF (pcekstok = true) THEN

		IF (dnew_stokretur > djmlbeli) THEN
			RAISE 'FXIK. Maaf Item : % tidak cukup untuk di retur.', pkodeitem;
		END IF;	
	END IF;

	UPDATE tbl_itemstok SET stok = dnew_stok, hppdasar = dhargahppdasar
	WHERE kodeitem = pkodeitem AND kantor = pnew_kantor;

	--IM--
	UPDATE tbl_imdt SET hppdasar = dhargahppdasar
	WHERE iddetail = pidetail AND notransaksi = pnotrs;

	--memperbaharui jumlah retur--
	UPDATE tbl_imdt SET jmlretur = dnew_stokretur
	WHERE kodeitem = pkodeitem AND notransaksi = pnotrsin;
		
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.fx_hpp_im_upd_for_retur(pidetail character varying, pnotrs character varying, pnotrsin character varying, pkodeitem character varying, pold_kantor character varying, pold_jumlah numeric, pold_satuan character varying, pnew_kantor character varying, pnew_jumlah numeric, pnew_satuan character varying, pdesdigit integer, pcekstok boolean) OWNER TO sysi5adm;

--
-- Name: getaccsetting(character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getaccsetting(kodesetting character varying) RETURNS character varying
    LANGUAGE plpgsql
    AS $$
DECLARE
  sAcc VARCHAR(50);
BEGIN

    sAcc = '';
    SELECT kodeacc INTO sAcc FROM tbl_perksetting WHERE accsetting = kodesetting;

    RETURN sAcc;
END;

 $$;


ALTER FUNCTION public.getaccsetting(kodesetting character varying) OWNER TO sysi5adm;

--
-- Name: gethargajual(character varying, character varying, character varying, numeric, character varying, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION gethargajual(kditem character varying, kdpelanggan character varying, satuankonv character varying, jumlah numeric, matauangtrs character varying, ratetrs numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  

     syshrgjual VARCHAR(10);
     tipemu VARCHAR(5);
     satuandasar VARCHAR(50);
     jmlJual NUMERIC DEFAULT 0;
     jmlkonversi NUMERIC DEFAULT 0;
     jmlsampai NUMERIC DEFAULT 0;
     hrgjual NUMERIC DEFAULT 0;
     hrgjual_fetch NUMERIC DEFAULT 0;
     levelhjpel INT;
     rateitem NUMERIC DEFAULT 0;
     ret_hj NUMERIC DEFAULT 0;
     done INT;
     sysdefhpp BOOLEAN DEFAULT FALSE; 
     hrgpokok NUMERIC DEFAULT 0; --#uhj
     hrgjualtmp NUMERIC DEFAULT 0;
     
     curHJ CURSOR FOR
        SELECT tbl_itemhj.HargaJual, tbl_itemhj.JmlSampai FROM tbl_itemhj WHERE
        (tbl_itemhj.TipeHJ = 'J') AND (tbl_itemhj.KodeItem = KdItem) AND (tbl_itemhj.Satuan = SatuanKonv)
        ORDER BY tbl_itemhj.JmlSampai;
     
BEGIN

     ret_hj = 0;

     SELECT tbl_matauang.tipe INTO tipemu
     FROM tbl_matauang WHERE tbl_matauang.matauang = matauangtrs;
     
     SELECT tbl_item.SistemHargaJual, tbl_item.Satuan, tbl_item.HargaJual1, 
     tbl_item.opsidefhargapokok --#uhj
     INTO syshrgjual, satuandasar, hrgjual, sysdefhpp
     FROM tbl_item WHERE (KodeItem = KdItem);

     --03/09/19 opsi default menggunakan harga pokok jika tidak memenuhi kriteria  //#uhj
     IF(sysdefhpp AND syshrgjual <> 'O') THEN

	SELECT tbl_itemsatuanjml.hargapokok 
	INTO hrgpokok
	FROM tbl_itemsatuanjml WHERE (KodeItem = KdItem) AND (tbl_itemsatuanjml.satuan = satuankonv);

	hrgjual = hrgpokok;
     END IF; 

     IF (SatuanKonv = satuandasar) THEN
        jmlkonversi = 1;
     ELSE       
        SELECT JumlahKonv INTO jmlkonversi
        FROM tbl_itemsatuanjml
        WHERE (KodeItem = KdItem) AND (Satuan = SatuanKonv);          
     END IF;

     IF (syshrgjual = 'O') THEN

        ret_hj = hrgjual * jmlkonversi;

     ELSEIF (syshrgjual = 'J') THEN

         jmlJual = Jumlah; --* jmlkonversi;
         OPEN curHJ;
         done = 0;

         WHILE FOUND AND done = 0 LOOP
         
             FETCH curHJ INTO hrgjual_fetch, jmlsampai;
             
                IF (jmlJual <= jmlsampai) THEN
                    done = 1;
                    hrgjual = hrgjual_fetch;
                ELSE
                    done = 0;                    
                END IF;
            
             
         END LOOP;
         
         ret_hj = hrgjual;-- * jmlkonversi;
         CLOSE curHJ;

     ELSEIF (syshrgjual = 'L') THEN

         SELECT tbl_supelgrup.LevelHarga INTO levelhjpel
         FROM tbl_supel INNER JOIN tbl_supelgrup ON (tbl_supel.KGrup = tbl_supelgrup.KGrup)
         WHERE (tbl_supel.Tipe = 'PL') AND (tbl_supel.Kode = KdPelanggan);

	IF (COALESCE(levelhjpel,0) = 0) THEN
		levelhjpel = 1;
	END IF;

         
         SELECT tbl_itemhj.HargaJual INTO hrgjualtmp
         FROM tbl_item LEFT OUTER JOIN tbl_itemhj ON (tbl_item.KodeItem = tbl_itemhj.KodeItem)
         WHERE (tbl_item.KodeItem = KdItem) AND
         (tbl_itemhj.TipeHJ = 'L') AND
         (tbl_item.SistemHargaJual = 'L') AND
         (tbl_itemhj.Level = levelhjpel) AND
         (tbl_itemhj.Satuan = SatuanKonv);

	--#uhj
	 IF(hrgjualtmp IS NOT NULL) OR (NOT sysdefhpp) THEN 
	   hrgjual = hrgjualtmp;
	 END IF;
	 
         ret_hj = hrgjual;-- * jmlkonversi;
         
     ELSEIF (syshrgjual = 'S') THEN
     
         SELECT tbl_itemhj.HargaJual INTO hrgjualtmp
         FROM tbl_item LEFT OUTER JOIN tbl_itemhj ON (tbl_item.KodeItem = tbl_itemhj.KodeItem)
         WHERE (tbl_item.KodeItem = KdItem) AND
            (tbl_itemhj.TipeHJ = 'S') AND
            (tbl_item.SistemHargaJual = 'S') AND
            (tbl_itemhj.Satuan = SatuanKonv);

	--#uhj
        IF(hrgjualtmp IS NOT NULL) OR (NOT sysdefhpp) THEN 
	   hrgjual = hrgjualtmp;
	END IF;

         ret_hj = hrgjual;
            
     END IF;

     IF (tipemu = 'x') OR (tipemu = '') THEN
	ret_hj = (ret_hj * RateTrs);
     ELSEIF (tipemu = '/') THEN
	ret_hj = (ret_hj / RateTrs);
     END IF;

     RETURN ret_hj;
     
END;

 $$;


ALTER FUNCTION public.gethargajual(kditem character varying, kdpelanggan character varying, satuankonv character varying, jumlah numeric, matauangtrs character varying, ratetrs numeric) OWNER TO sysi5adm;

--
-- Name: gethargajualitem(character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION gethargajualitem(kditem character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  

     syshrgjual VARCHAR(10);
     tipemu VARCHAR(5);
     satuandasar VARCHAR(50);
     jmlJual NUMERIC DEFAULT 0;
     jmlkonversi NUMERIC DEFAULT 0;
     jmlsampai NUMERIC DEFAULT 0;
     hrgjual NUMERIC DEFAULT 0;
     hrgjual_fetch NUMERIC DEFAULT 0;
     levelhjpel INT;
     rateitem NUMERIC DEFAULT 0;
     ret_hj NUMERIC DEFAULT 0;
     done INT;
     sysdefhpp BOOLEAN DEFAULT FALSE; 
     hrgpokok NUMERIC DEFAULT 0;
     hrgjualtmp NUMERIC DEFAULT 0; 
     
     curHJ CURSOR FOR
        SELECT tbl_itemhj.HargaJual, tbl_itemhj.JmlSampai FROM tbl_itemhj WHERE
        (tbl_itemhj.TipeHJ = 'J') AND (tbl_itemhj.KodeItem = KdItem) AND (tbl_itemhj.Satuan = satuandasar)
        ORDER BY tbl_itemhj.JmlSampai;
     
BEGIN

     ret_hj = 0;
  
     
     SELECT tbl_item.SistemHargaJual, tbl_item.Satuan, tbl_item.HargaJual1,
     tbl_item.opsidefhargapokok
     INTO syshrgjual, satuandasar, hrgjual, sysdefhpp
     FROM tbl_item WHERE (KodeItem = KdItem);

       --03/09/19 opsi default menggunakan harga pokok jika tidak memenuhi kriteria 
     IF(sysdefhpp AND syshrgjual <> 'O') THEN

	SELECT tbl_itemsatuanjml.hargapokok 
	INTO hrgpokok
	FROM tbl_itemsatuanjml WHERE (KodeItem = KdItem) AND (tbl_itemsatuanjml.satuan = satuandasar);

	hrgjual = hrgpokok;
     END IF; 
   

     IF (syshrgjual = 'O') THEN

        ret_hj = hrgjual;

     ELSEIF (syshrgjual = 'J') THEN

         jmlJual = 1;
         OPEN curHJ;
         done = 0;

         WHILE FOUND AND done = 0 LOOP
         
             FETCH curHJ INTO hrgjual_fetch, jmlsampai;
             
                IF (jmlJual <= jmlsampai) THEN
                    done = 1;
                    hrgjual = hrgjual_fetch;
                ELSE
                    done = 0;                    
                END IF;
            
             
         END LOOP;
         
         ret_hj = hrgjual;
         CLOSE curHJ;

     ELSEIF (syshrgjual = 'L') THEN

         levelhjpel = 1;
         
         SELECT tbl_itemhj.HargaJual INTO hrgjualtmp 
         FROM tbl_item LEFT OUTER JOIN tbl_itemhj ON (tbl_item.KodeItem = tbl_itemhj.KodeItem)
         WHERE (tbl_item.KodeItem = KdItem) AND
         (tbl_itemhj.TipeHJ = 'L') AND
         (tbl_item.SistemHargaJual = 'L') AND
         (tbl_itemhj.Level = levelhjpel) AND
         (tbl_itemhj.Satuan = satuandasar);

	 IF(hrgjualtmp IS NOT NULL) OR (NOT sysdefhpp) THEN 
	   hrgjual = hrgjualtmp;
	 END IF;
	 
         ret_hj = hrgjual;

         
     ELSEIF (syshrgjual = 'S') THEN
     
         SELECT tbl_itemhj.HargaJual INTO hrgjualtmp
         FROM tbl_item LEFT OUTER JOIN tbl_itemhj ON (tbl_item.KodeItem = tbl_itemhj.KodeItem)
         WHERE (tbl_item.KodeItem = KdItem) AND
            (tbl_itemhj.TipeHJ = 'S') AND
            (tbl_item.SistemHargaJual = 'S') AND
            (tbl_itemhj.Satuan = satuandasar);

         IF(hrgjualtmp IS NOT NULL) OR (NOT sysdefhpp) THEN 
	   hrgjual = hrgjualtmp;
	 END IF;

         ret_hj = hrgjual;
            
     END IF;
    

     RETURN ret_hj;
     
END;

 $$;


ALTER FUNCTION public.gethargajualitem(kditem character varying) OWNER TO sysi5adm;

--
-- Name: gethargajualpil(character varying, character varying, character varying, numeric, character varying, numeric, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION gethargajualpil(kditem character varying, kdpelanggan character varying, satuankonv character varying, jumlah numeric, matauangtrs character varying, ratetrs numeric, syshrgj character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  

     syshrgjual VARCHAR(10);
     tipemu VARCHAR(5);
     satuandasar VARCHAR(50);
     jmlJual NUMERIC DEFAULT 0;
     jmlkonversi NUMERIC DEFAULT 0;
     jmlsampai NUMERIC DEFAULT 0;
     hrgjual NUMERIC DEFAULT 0;
     hrgjual_fetch NUMERIC DEFAULT 0;
     levelhjpel INT;
     rateitem NUMERIC DEFAULT 0;
     ret_hj NUMERIC DEFAULT 0;
     done INT;
     sysdefhpp BOOLEAN DEFAULT FALSE; 
     hrgpokok NUMERIC DEFAULT 0;
     hrgjualtmp NUMERIC DEFAULT 0;
     
     curHJ CURSOR FOR
        SELECT tbl_itemhj.HargaJual, tbl_itemhj.JmlSampai FROM tbl_itemhj WHERE
        (tbl_itemhj.TipeHJ = 'J') AND (tbl_itemhj.KodeItem = KdItem) AND (tbl_itemhj.Satuan = SatuanKonv)
        ORDER BY tbl_itemhj.JmlSampai;
     
BEGIN

     ret_hj = 0;

     SELECT tbl_matauang.tipe INTO tipemu
     FROM tbl_matauang WHERE tbl_matauang.matauang = matauangtrs;
     
     SELECT tbl_item.Satuan, tbl_item.HargaJual1,
     tbl_item.opsidefhargapokok
     INTO satuandasar, hrgjual, sysdefhpp
     FROM tbl_item WHERE (KodeItem = KdItem);

		 syshrgjual = SysHrgJ;
		 
      --03/09/19 opsi default menggunakan harga pokok jika tidak memenuhi kriteria 
     IF(sysdefhpp AND syshrgjual <> 'O') THEN

	SELECT tbl_itemsatuanjml.hargapokok 
	INTO hrgpokok
	FROM tbl_itemsatuanjml WHERE (KodeItem = KdItem) AND (tbl_itemsatuanjml.satuan = satuankonv);

	hrgjual = hrgpokok;
     END IF; 
     

     IF (SatuanKonv = satuandasar) THEN
        jmlkonversi = 1;
     ELSE       
        SELECT JumlahKonv INTO jmlkonversi
        FROM tbl_itemsatuanjml
        WHERE (KodeItem = KdItem) AND (Satuan = SatuanKonv);          
     END IF;

     IF (syshrgjual = 'O') THEN

        ret_hj = hrgjual * jmlkonversi;

     ELSEIF (syshrgjual = 'J') THEN

         jmlJual = Jumlah; --* jmlkonversi;
         OPEN curHJ;
         done = 0;

         WHILE FOUND AND done = 0 LOOP
         
             FETCH curHJ INTO hrgjual_fetch, jmlsampai;
             
                IF (jmlJual <= jmlsampai) THEN
                    done = 1;
                    hrgjual = hrgjual_fetch;
                ELSE
                    done = 0;                    
                END IF;
            
             
         END LOOP;
         
         ret_hj = hrgjual;-- * jmlkonversi;
         CLOSE curHJ;

     ELSEIF (syshrgjual = 'L') THEN

         SELECT tbl_supelgrup.LevelHarga INTO levelhjpel
         FROM tbl_supel INNER JOIN tbl_supelgrup ON (tbl_supel.KGrup = tbl_supelgrup.KGrup)
         WHERE (tbl_supel.Tipe = 'PL') AND (tbl_supel.Kode = KdPelanggan);

	IF (COALESCE(levelhjpel,0) = 0) THEN
		levelhjpel = 1;
	END IF;

         
         SELECT tbl_itemhj.HargaJual INTO hrgjualtmp
         FROM tbl_item LEFT OUTER JOIN tbl_itemhj ON (tbl_item.KodeItem = tbl_itemhj.KodeItem)
         WHERE (tbl_item.KodeItem = KdItem) AND
         (tbl_itemhj.TipeHJ = 'L') AND
         --(tbl_item.SistemHargaJual = 'L') AND--
         (tbl_itemhj.Level = levelhjpel) AND
         (tbl_itemhj.Satuan = SatuanKonv);

	 IF(hrgjualtmp IS NOT NULL) OR (NOT sysdefhpp) THEN 
	   hrgjual = hrgjualtmp;
	 END IF;
	 
         ret_hj = hrgjual;-- * jmlkonversi;
         
     ELSEIF (syshrgjual = 'S') THEN
     
         SELECT tbl_itemhj.HargaJual INTO hrgjualtmp
         FROM tbl_item LEFT OUTER JOIN tbl_itemhj ON (tbl_item.KodeItem = tbl_itemhj.KodeItem)
         WHERE (tbl_item.KodeItem = KdItem) AND
            (tbl_itemhj.TipeHJ = 'S') AND
            --(tbl_item.SistemHargaJual = 'S') AND--
            (tbl_itemhj.Satuan = SatuanKonv);

	 IF(hrgjualtmp IS NOT NULL) OR (NOT sysdefhpp) THEN 
	   hrgjual = hrgjualtmp;
	 END IF;

	 ret_hj = hrgjual;
         
            
     END IF;

     IF (tipemu = 'x') OR (tipemu = '') THEN
	ret_hj = (ret_hj * RateTrs);
     ELSEIF (tipemu = '/') THEN
	ret_hj = (ret_hj / RateTrs);
     END IF;

     RETURN ret_hj;
     
END;

 $$;


ALTER FUNCTION public.gethargajualpil(kditem character varying, kdpelanggan character varying, satuankonv character varying, jumlah numeric, matauangtrs character varying, ratetrs numeric, syshrgj character varying) OWNER TO sysi5adm;

--
-- Name: getincludetax(numeric, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getincludetax(dharga numeric, dtax numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
   dret NUMERIC;
   dxtax NUMERIC;
BEGIN
    dret = 0;
    
    IF (dtax > 0) THEN
    dxtax = 100 + dtax;
    dret = dharga - ((100/dxtax) * dharga);
    ELSE
    dret = 0;
    END IF;
    
    RETURN dret;
END;
 $$;


ALTER FUNCTION public.getincludetax(dharga numeric, dtax numeric) OWNER TO sysi5adm;

--
-- Name: getincludetax_v2(numeric, numeric, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getincludetax_v2(dharga numeric, dtax numeric, sjenispajak character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
   dret NUMERIC;
   dxtax NUMERIC;
   dDpp NUMERIC;
   dDppNilaiLain NUMERIC;
BEGIN
    dret = 0;
    
    IF (dtax > 0) THEN
        IF (sjenispajak = '1112') THEN 
            dxtax = 100 + 11;
            dDpp = (100 / dxtax) * dharga;
            dDppNilaiLain = (11.0/12.0) * dDpp;
            dret = (dtax / 100) * dDppNilaiLain;
        ELSE
            dxtax = 100 + dtax;
            dret = dharga - ((100 / dxtax) * dharga);
        END IF;
    ELSE
        dret = 0;
    END IF;

    RETURN dret;
END;
$$;


ALTER FUNCTION public.getincludetax_v2(dharga numeric, dtax numeric, sjenispajak character varying) OWNER TO sysi5adm;

--
-- Name: getincludetaxppnbm(numeric, numeric, numeric, text); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getincludetaxppnbm(dharga numeric, dtax numeric, dtaxppnbm numeric, sjenispajak text) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
   dret NUMERIC;
   dxtax NUMERIC;
   dDpp NUMERIC;
   dDppNilaiLain NUMERIC;
BEGIN
    dret = 0;
    
    IF (dtax > 0) THEN
        IF (sjenispajak = '1112') THEN 
            dxtax = 100 + 11;
            dDpp = (100 / dxtax) * dharga;
            dDppNilaiLain = (11.0 / 12.0) * dDpp;
						dret = (dtaxppnbm / 100) * dDpp;
        ELSE
            dxtax = 100 + dtax;
            dDpp = (100 / dxtax) * dharga;
						dret = (dtaxppnbm / 100) * dDpp;
        END IF;
    ELSE
        dret = 0;
    END IF;

    RETURN dret;
END;
$$;


ALTER FUNCTION public.getincludetaxppnbm(dharga numeric, dtax numeric, dtaxppnbm numeric, sjenispajak text) OWNER TO sysi5adm;

--
-- Name: getitemsatuandasar(character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getitemsatuandasar(pkodeitem character varying) RETURNS character varying
    LANGUAGE plpgsql
    AS $$
DECLARE
  sSatuanDasar VARCHAR(50);
BEGIN
    sSatuanDasar = '';

    SELECT tbl_itemsatuanjml.Satuan INTO sSatuanDasar
    FROM
        tbl_item
    INNER JOIN tbl_itemsatuanjml ON (tbl_item.KodeItem = tbl_itemsatuanjml.KodeItem)
    WHERE
       (tbl_item.KodeItem = pkodeitem) AND 
       (tbl_itemsatuanjml.Tipe = 'D');

    RETURN sSatuanDasar;

END;
 $$;


ALTER FUNCTION public.getitemsatuandasar(pkodeitem character varying) OWNER TO sysi5adm;

--
-- Name: getjmltransaksi(character varying, timestamp without time zone, timestamp without time zone); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getjmltransaksi(skodesupel character varying, ptgldari timestamp without time zone, ptglsampai timestamp without time zone) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
   djmltrs NUMERIC;
   djmltrsjl NUMERIC;
   djmltrstkt NUMERIC;
BEGIN
    djmltrs = 0;
    djmltrsjl = 0;
    djmltrstkt = 0;
    
    SELECT COALESCE(COUNT(tbl_ikhd.notransaksi),0) AS jmltrsjl INTO djmltrsjl  
    FROM tbl_ikhd 
    WHERE (tbl_ikhd.kodesupel = skodesupel) 
    AND (tbl_ikhd.tipe IN ('JL', 'TRBCIMPJL', 'KSR', 'TRBCIMPKSR')) 
    AND (tbl_ikhd.tanggal BETWEEN ptgldari AND ptglsampai);

    SELECT COALESCE(COUNT(tbl_itkthd.notransaksi),0) AS jmltrstkt INTO djmltrstkt  
    FROM tbl_itkthd 
    WHERE (tbl_itkthd.kodesupel = skodesupel) 
    AND (tbl_itkthd.tipe IN ('TKT', 'TRBCIMPTKT')) 
    AND (tbl_itkthd.tanggal BETWEEN ptgldari AND ptglsampai);

    djmltrs = djmltrsjl + djmltrstkt;
    
    RETURN djmltrs;
END;
 $$;


ALTER FUNCTION public.getjmltransaksi(skodesupel character varying, ptgldari timestamp without time zone, ptglsampai timestamp without time zone) OWNER TO sysi5adm;

--
-- Name: getjumlahsatuan(character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getjumlahsatuan(kditem character varying, satuankonv character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  satuandasar VARCHAR(50);
  jmlkonversi NUMERIC DEFAULT 0;
  ret_total NUMERIC DEFAULT 0;
BEGIN

     SELECT Satuan INTO satuandasar
     FROM tbl_item WHERE (KodeItem = KdItem);

     IF (SatuanKonv = satuandasar) THEN
        jmlkonversi = 1;
     ELSE        
        SELECT JumlahKonv INTO jmlkonversi
        FROM tbl_itemsatuanjml
        WHERE (KodeItem = KdItem) AND (Satuan = SatuanKonv);             
     END IF;

     ret_total = jmlkonversi;

     RETURN ret_total;
     
END;

 $$;


ALTER FUNCTION public.getjumlahsatuan(kditem character varying, satuankonv character varying) OWNER TO sysi5adm;

--
-- Name: getkategorikas(character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getkategorikas(skodekategori character varying) RETURNS character varying
    LANGUAGE plpgsql
    AS $$
DECLARE
  sNama VARCHAR(150);
BEGIN

    sNama = '';
    SELECT namakategori INTO sNama FROM tbl_kategori_kas WHERE kodekategori = skodekategori;

    RETURN sNama;
END;

 $$;


ALTER FUNCTION public.getkategorikas(skodekategori character varying) OWNER TO sysi5adm;

--
-- Name: getkonvsatuandasar(character varying, character varying, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getkonvsatuandasar(kditem character varying, satuankonv character varying, jmldasar numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  satuandasar VARCHAR(50);
  jmlkonversi NUMERIC DEFAULT 0;
  ret_total NUMERIC DEFAULT 0;
  bdasar BOOLEAN;
BEGIN

     bdasar = false;
     ret_total = 0;
     
     SELECT Satuan INTO satuandasar
     FROM tbl_item WHERE (KodeItem = KdItem);

     IF (SatuanKonv = satuandasar) THEN
        jmlkonversi = 1;
        bdasar = true;
     ELSE        
        SELECT JumlahKonv INTO jmlkonversi
        FROM tbl_itemsatuanjml
        WHERE (KodeItem = KdItem) AND (Satuan = SatuanKonv);             
     END IF;
    
     IF (bdasar = true) THEN
	ret_total = jmldasar;
     ELSE
	ret_total = div_value(jmldasar, jmlkonversi, 3);
     END IF;

     RETURN ret_total;
     
END;

 $$;


ALTER FUNCTION public.getkonvsatuandasar(kditem character varying, satuankonv character varying, jmldasar numeric) OWNER TO sysi5adm;

--
-- Name: getlastupdhp(character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getlastupdhp(skodeitem character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
    dTmpHp NUMERIC;
BEGIN

    --Fungsi Ini Hanya Dipakai Saat Rekap Data HP --
    dTmpHp = 0;
    
    --SELECT TmpHp INTO dTmpHp 
    --FROM tbl_item WHERE KodeItem = sKodeItem;
    
    IF (dTmpHp = 0) THEN
       SELECT tbl_itemsatuanjml.HargaPokok INTO dTmpHp
       FROM tbl_item
       INNER JOIN tbl_itemsatuanjml ON (tbl_item.KodeItem = tbl_itemsatuanjml.KodeItem) 
       WHERE (tbl_item.KodeItem = sKodeItem) AND (tbl_itemsatuanjml.Tipe = 'D');
    END IF;
    
  RETURN dTmpHp;
     
END;

 $$;


ALTER FUNCTION public.getlastupdhp(skodeitem character varying) OWNER TO sysi5adm;

--
-- Name: getmulocal(); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getmulocal() RETURNS character varying
    LANGUAGE plpgsql
    AS $$
DECLARE
  sMu VARCHAR(50);
BEGIN

    sMu = '';
    SELECT matauang INTO sMu FROM tbl_matauang WHERE utama = true;

    RETURN sMu;
END;

 $$;


ALTER FUNCTION public.getmulocal() OWNER TO sysi5adm;

--
-- Name: getnamatipeitem(character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getnamatipeitem(ptipeitem character varying) RETURNS character varying
    LANGUAGE plpgsql
    AS $$
DECLARE
  sNama VARCHAR(20);
BEGIN
  IF (PTipeItem = '1') THEN
     sNama = 'INV';
  ELSEIF (PTipeItem = '2') THEN
     sNama = 'SRV';
  ELSEIF (PTipeItem = '3') THEN
     sNama = 'ASM';
  ELSEIF (PTipeItem = '4') THEN
     sNama = 'NONINV';
  END IF;

  RETURN sNama;
END;

 $$;


ALTER FUNCTION public.getnamatipeitem(ptipeitem character varying) OWNER TO sysi5adm;

--
-- Name: getpenjualanjenis(character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getpenjualanjenis(psupel character varying, pwilayah character varying, psubwil character varying) RETURNS character varying
    LANGUAGE plpgsql
    AS $$
	DECLARE recData RECORD;
	DECLARE sGJenis VARCHAR(50);
	DECLARE sRes VARCHAR(200);
	DECLARE iCount INT;

BEGIN
	
	sRes = '';
	sGJenis = '';
	iCount = 0;
	

	IF (psupel <> '' AND pwilayah <> ''  AND psubwil <> '' ) THEN
		FOR recData IN (
			SELECT tbl_item.jenis
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			INNER JOIN tbl_supel_wil ON (tbl_supel.kdwilayah = tbl_supel_wil.kode)        
			WHERE tbl_supel.kdwilayah = pwilayah AND tbl_supel.kdsubwil = psubwil AND tbl_supel.kode = psupel
			GROUP BY tbl_item.jenis
		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.jenis || '';	

			ELSE
				sRes = recData.jenis;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;

	ELSEIF (pwilayah <> '' AND psubwil <> '' AND psupel = '' ) THEN
		FOR recData IN (
			SELECT tbl_item.jenis
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			INNER JOIN tbl_supel_wil ON (tbl_supel.kdwilayah = tbl_supel_wil.kode)        
			WHERE tbl_supel.kdwilayah = pwilayah AND tbl_supel.kdsubwil = psubwil
			GROUP BY tbl_item.jenis

		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.jenis || '';	

			ELSE
				sRes = recData.jenis;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;

	ELSEIF (pwilayah <> '' AND psupel <> '' AND psubwil = '' ) THEN
		FOR recData IN (
			SELECT tbl_item.jenis
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			INNER JOIN tbl_supel_wil ON (tbl_supel.kdwilayah = tbl_supel_wil.kode)        
			WHERE tbl_supel.kdwilayah = pwilayah AND tbl_supel.kode = psupel
			GROUP BY tbl_item.jenis

		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.jenis || '';	

			ELSE
				sRes = recData.jenis;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;

	ELSEIF (pwilayah <> '' AND psupel = '' AND psubwil = '') THEN
		FOR recData IN (
			SELECT tbl_item.jenis
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			WHERE tbl_supel.kdwilayah = pwilayah
			GROUP BY tbl_item.jenis

		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.jenis || '';	

			ELSE
				sRes = recData.jenis;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;

	END IF;



    sRes = trim(sRes);
    RETURN sRes ;
END;

 $$;


ALTER FUNCTION public.getpenjualanjenis(psupel character varying, pwilayah character varying, psubwil character varying) OWNER TO sysi5adm;

--
-- Name: getpenjualanjenis_v2(character varying, character varying, character varying, timestamp without time zone, timestamp without time zone); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getpenjualanjenis_v2(psupel character varying, pwilayah character varying, psubwil character varying, ptgldari timestamp without time zone, ptglsampai timestamp without time zone) RETURNS character varying
    LANGUAGE plpgsql
    AS $$
	DECLARE recData RECORD;
	DECLARE sGJenis VARCHAR(50);
	DECLARE sRes TEXT;
	DECLARE iCount INT;

BEGIN

	--Perbaikan filter, tambah parameter tanggal [YANA] - 17-04-2018--
	
	sRes = '';
	sGJenis = '';
	iCount = 0;
	

	IF (psupel <> '' AND pwilayah <> ''  AND psubwil <> '' ) THEN
		FOR recData IN (
			SELECT tbl_item.jenis
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			INNER JOIN tbl_supel_wil ON (tbl_supel.kdwilayah = tbl_supel_wil.kode)        
			WHERE tbl_supel.kdwilayah = pwilayah AND tbl_supel.kdsubwil = psubwil AND tbl_supel.kode = psupel AND tbl_ikhd.tanggal BETWEEN ptgldari AND ptglsampai 
			GROUP BY tbl_item.jenis
		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.jenis || '';	

			ELSE
				sRes = recData.jenis;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;

	ELSEIF (pwilayah <> '' AND psubwil <> '' AND psupel = '' ) THEN
		FOR recData IN (
			SELECT tbl_item.jenis
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			INNER JOIN tbl_supel_wil ON (tbl_supel.kdwilayah = tbl_supel_wil.kode)        
			WHERE tbl_supel.kdwilayah = pwilayah AND tbl_supel.kdsubwil = psubwil AND tbl_ikhd.tanggal BETWEEN ptgldari AND ptglsampai 
			GROUP BY tbl_item.jenis

		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.jenis || '';	

			ELSE
				sRes = recData.jenis;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;

	ELSEIF (pwilayah <> '' AND psupel <> '' AND psubwil = '' ) THEN
		FOR recData IN (
			SELECT tbl_item.jenis
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			INNER JOIN tbl_supel_wil ON (tbl_supel.kdwilayah = tbl_supel_wil.kode)        
			WHERE tbl_supel.kdwilayah = pwilayah AND tbl_supel.kode = psupel AND tbl_ikhd.tanggal BETWEEN ptgldari AND ptglsampai 
			GROUP BY tbl_item.jenis

		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.jenis || '';	

			ELSE
				sRes = recData.jenis;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;

	ELSEIF (pwilayah <> '' AND psupel = '' AND psubwil = '') THEN
		FOR recData IN (
			SELECT tbl_item.jenis
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			WHERE tbl_supel.kdwilayah = pwilayah AND tbl_ikhd.tanggal BETWEEN ptgldari AND ptglsampai 
			GROUP BY tbl_item.jenis

		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.jenis || '';	

			ELSE
				sRes = recData.jenis;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;

	END IF;



    sRes = trim(sRes);
    RETURN sRes ;
END;

 $$;


ALTER FUNCTION public.getpenjualanjenis_v2(psupel character varying, pwilayah character varying, psubwil character varying, ptgldari timestamp without time zone, ptglsampai timestamp without time zone) OWNER TO sysi5adm;

--
-- Name: getpenjualanmerek(character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getpenjualanmerek(psupel character varying, pwilayah character varying, psubwil character varying) RETURNS character varying
    LANGUAGE plpgsql
    AS $$
	DECLARE recData RECORD;
	DECLARE sGMerek VARCHAR(50);
	DECLARE sRes VARCHAR(200);
	DECLARE iCount INT;

BEGIN
	
	sRes = '';
	sGMerek = '';
	iCount = 0;
	

	IF (psupel <> '' AND pwilayah <> ''  AND psubwil <> '' ) THEN
		FOR recData IN (
			SELECT tbl_item.merek
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			INNER JOIN tbl_supel_wil ON (tbl_supel.kdwilayah = tbl_supel_wil.kode)        
			WHERE tbl_supel.kdwilayah = pwilayah AND tbl_supel.kdsubwil = psubwil AND tbl_supel.kode = psupel
			GROUP BY tbl_item.merek
		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.merek || '';	

			ELSE
				sRes = recData.merek;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;

	ELSEIF (pwilayah <> '' AND psubwil <> '' AND psupel = '' ) THEN
		FOR recData IN (
			SELECT tbl_item.merek
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			INNER JOIN tbl_supel_wil ON (tbl_supel.kdwilayah = tbl_supel_wil.kode)        
			WHERE tbl_supel.kdwilayah = pwilayah AND tbl_supel.kdsubwil = psubwil
			GROUP BY tbl_item.merek

		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.merek || '';	

			ELSE
				sRes = recData.merek;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;

	ELSEIF (pwilayah <> '' AND psupel <> '' AND psubwil = '' ) THEN
		FOR recData IN (
			SELECT tbl_item.merek
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			INNER JOIN tbl_supel_wil ON (tbl_supel.kdwilayah = tbl_supel_wil.kode)        
			WHERE tbl_supel.kdwilayah = pwilayah AND tbl_supel.kode = psupel
			GROUP BY tbl_item.merek

		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.merek || '';	

			ELSE
				sRes = recData.merek;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;


	ELSEIF (pwilayah <> '' AND psupel = '' AND psubwil = '') THEN
		FOR recData IN (
			SELECT tbl_item.merek
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			WHERE tbl_supel.kdwilayah = pwilayah
			GROUP BY tbl_item.merek

		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.merek || '';	

			ELSE
				sRes = recData.merek;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;

	END IF;



    sRes = trim(sRes);
    RETURN sRes ;
END;

 $$;


ALTER FUNCTION public.getpenjualanmerek(psupel character varying, pwilayah character varying, psubwil character varying) OWNER TO sysi5adm;

--
-- Name: getpenjualanmerek_v2(character varying, character varying, character varying, timestamp without time zone, timestamp without time zone); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getpenjualanmerek_v2(psupel character varying, pwilayah character varying, psubwil character varying, ptgldari timestamp without time zone, ptglsampai timestamp without time zone) RETURNS character varying
    LANGUAGE plpgsql
    AS $$
	DECLARE recData RECORD;
	DECLARE sGMerek VARCHAR(50);
	DECLARE sRes TEXT;
	DECLARE iCount INT;

BEGIN
	--Perbaikan filter, tambah parameter tanggal [YANA] - 17-04-2018--
	
	sRes = '';
	sGMerek = '';
	iCount = 0;
	

	IF (psupel <> '' AND pwilayah <> ''  AND psubwil <> '' ) THEN
		FOR recData IN (
			SELECT tbl_item.merek
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			INNER JOIN tbl_supel_wil ON (tbl_supel.kdwilayah = tbl_supel_wil.kode)        
			WHERE tbl_supel.kdwilayah = pwilayah AND tbl_supel.kdsubwil = psubwil AND tbl_supel.kode = psupel AND tbl_ikhd.tanggal BETWEEN ptgldari AND ptglsampai 
			GROUP BY tbl_item.merek
		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.merek || '';	

			ELSE
				sRes = recData.merek;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;

	ELSEIF (pwilayah <> '' AND psubwil <> '' AND psupel = '' ) THEN
		FOR recData IN (
			SELECT tbl_item.merek
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			INNER JOIN tbl_supel_wil ON (tbl_supel.kdwilayah = tbl_supel_wil.kode)        
			WHERE tbl_supel.kdwilayah = pwilayah AND tbl_supel.kdsubwil = psubwil AND tbl_ikhd.tanggal BETWEEN ptgldari AND ptglsampai 
			GROUP BY tbl_item.merek

		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.merek || '';	

			ELSE
				sRes = recData.merek;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;

	ELSEIF (pwilayah <> '' AND psupel <> '' AND psubwil = '' ) THEN
		FOR recData IN (
			SELECT tbl_item.merek
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			INNER JOIN tbl_supel_wil ON (tbl_supel.kdwilayah = tbl_supel_wil.kode)        
			WHERE tbl_supel.kdwilayah = pwilayah AND tbl_supel.kode = psupel AND tbl_ikhd.tanggal BETWEEN ptgldari AND ptglsampai 
			GROUP BY tbl_item.merek

		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.merek || '';	

			ELSE
				sRes = recData.merek;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;


	ELSEIF (pwilayah <> '' AND psupel = '' AND psubwil = '') THEN
		FOR recData IN (
			SELECT tbl_item.merek
			FROM tbl_ikhd 
			INNER JOIN tbl_ikdt ON (tbl_ikdt.notransaksi = tbl_ikhd.notransaksi)
			INNER JOIN tbl_item ON (tbl_ikdt.kodeitem = tbl_item.kodeitem) 
			INNER JOIN tbl_supel ON (tbl_ikhd.kodesupel = tbl_supel.kode) 
			WHERE tbl_supel.kdwilayah = pwilayah AND tbl_ikhd.tanggal BETWEEN ptgldari AND ptglsampai 
			GROUP BY tbl_item.merek

		) LOOP	
			IF (iCount > 0) THEN

				sRes = sRes || ', ' || recData.merek || '';	

			ELSE
				sRes = recData.merek;

			END IF;

			iCount = iCount + 1;
			
		END LOOP;

	END IF;



    sRes = trim(sRes);
    RETURN sRes ;
END;

 $$;


ALTER FUNCTION public.getpenjualanmerek_v2(psupel character varying, pwilayah character varying, psubwil character varying, ptgldari timestamp without time zone, ptglsampai timestamp without time zone) OWNER TO sysi5adm;

--
-- Name: getstocksebelumopname(character varying, character varying, numeric, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getstocksebelumopname(kodeitem character varying, kodekantor character varying, bulan numeric, tahun numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
    jmlMasuk NUMERIC DEFAULT 0;
    jmlKeluar NUMERIC DEFAULT 0;
    jmlStok NUMERIC DEFAULT 0;
    tmpBulan NUMERIC DEFAULT 0;
    tmpTahun NUMERIC DEFAULT 0;
    tmpBulanSblm NUMERIC DEFAULT 0;
    tmpTahunSblm NUMERIC DEFAULT 0;    
    startDate timestamp without time zone;
    endDate timestamp without time zone;
    nextMonth timestamp without time zone;
    
    sPeriode VARCHAR(10);
    sBln2Dgt VARCHAR(2);
      
BEGIN

    IF (char_length(CAST(Bulan as VARCHAR))=1) THEN
       sBln2Dgt = '0' || CAST(Bulan as VARCHAR);
    ELSE
       sBln2Dgt = CAST(Bulan as VARCHAR);
    END IF;
    
    startDate = DATE(Tahun || '-' || CAST(Bulan as VARCHAR) || '-' || '01');
    sPeriode = Tahun || '-' || sBln2Dgt;
    
    IF (Bulan = 12) THEN        
       tmpTahun = Tahun  + 1;
       nextMonth = DATE(tmpTahun || '-' || 1 || '-' || '01');       
    ELSE
       tmpBulan = Bulan + 1;
       nextMonth = DATE(Tahun || '-' || tmpBulan || '-' || '01');
    END IF;
    
    IF (Bulan = 1) THEN
       tmpBulanSblm = 12;
       tmpTahunSblm = Tahun - 1;
    ELSE
       tmpBulanSblm = Bulan - 1;
       tmpTahunSblm = Tahun;
    END IF;
    
    --endDate = ADDTIME(nextMonth, '-00:00:00.01');
    
    endDate = nextMonth - interval '1 second';
    
    SELECT SUM(Masuk) , SUM(Keluar)  INTO jmlMasuk, jmlKeluar FROM 
    (

       -- REKAP SALDO AWAL MASA AKUNTANSI --
           
       SELECT 
           GetJumlahSatuan(tbl_imdt.KodeItem, tbl_imdt.Satuan) * tbl_imdt.Jumlah AS Masuk,
           0 AS Keluar
       FROM
          tbl_imhd
          INNER JOIN tbl_imdt ON (tbl_imhd.NoTransaksi = tbl_imdt.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_imdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe = '1') AND 
          (tbl_imhd.Tipe IN ('SA')) AND 
          (tbl_imhd.Tanggal BETWEEN startDate AND endDate) AND 
          (tbl_imdt.KodeItem = KodeItem) AND 
          (tbl_imdt.sakantor = KodeKantor)
              
       UNION ALL

       --REKAP SALDO AWAL BULANAN --
           
       SELECT 
           tbl_item_rekap.Akhir AS Masuk, 0 AS Keluar
       FROM tbl_item_rekap
       WHERE
          (tbl_item_rekap.Bulan = tmpBulanSblm) AND 
          (tbl_item_rekap.Tahun = tmpTahunSblm) AND 
          (tbl_item_rekap.KodeItem = KodeItem) AND
          (tbl_item_rekap.KodeKantor = KodeKantor)

       UNION ALL
           
       -- REKAP PEMBELIAN --
           
       SELECT 
           GetJumlahSatuan(tbl_imdt.KodeItem, tbl_imdt.Satuan) * tbl_imdt.Jumlah AS Masuk,
           0 AS Keluar
       FROM
          tbl_imhd
          INNER JOIN tbl_imdt ON (tbl_imhd.NoTransaksi = tbl_imdt.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_imdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe = '1') AND 
          (tbl_imhd.Tipe NOT IN ('RB', 'SA')) AND 
          (tbl_imhd.Tanggal BETWEEN startDate AND endDate) AND 
          (tbl_imdt.KodeItem = KodeItem) AND 
          (tbl_imhd.KantorTujuan = KodeKantor)
              
       UNION ALL
          
       -- REKAP RETUR JUAL --
          
       SELECT 
          GetJumlahSatuan(tbl_ikdt.KodeItem, tbl_ikdt.Satuan) * tbl_ikdt.Jumlah AS Masuk,
          0 AS Keluar
       FROM
          tbl_ikdt
          INNER JOIN tbl_ikhd ON (tbl_ikdt.NoTransaksi = tbl_ikhd.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_ikdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe = '1') AND 
          (tbl_ikhd.Tipe = 'RJ') AND 
          (tbl_ikhd.Tanggal BETWEEN startDate AND endDate) AND 
          (tbl_ikdt.KodeItem = KodeItem) AND 
          (tbl_ikhd.KantorDari = KodeKantor)               
          
       UNION ALL
          
       -- REKAP PENJUALAN --
              
       SELECT 
         0 AS Masuk,
         GetJumlahSatuan(tbl_ikdt.KodeItem, tbl_ikdt.Satuan) * tbl_ikdt.Jumlah AS Keluar
       FROM
         tbl_ikdt
         INNER JOIN tbl_ikhd ON (tbl_ikdt.NoTransaksi = tbl_ikhd.NoTransaksi)
         INNER JOIN tbl_item ON (tbl_ikdt.KodeItem = tbl_item.KodeItem)
       WHERE
         (tbl_item.Tipe = '1') AND 
         (tbl_ikhd.Tipe <> 'RJ') AND 
         (tbl_ikhd.Tanggal BETWEEN startDate AND endDate) AND 
         (tbl_ikdt.KodeItem = KodeItem) AND 
         (tbl_ikhd.KantorDari = KodeKantor)               
          
       UNION ALL
          
       -- REKAP RETUR BELI --
          
       SELECT 
         0 AS Masuk,
         GetJumlahSatuan(tbl_imdt.KodeItem, tbl_imdt.Satuan) * tbl_imdt.Jumlah AS Keluar
       FROM
         tbl_imhd
         INNER JOIN tbl_imdt ON (tbl_imhd.NoTransaksi = tbl_imdt.NoTransaksi)
         INNER JOIN tbl_item ON (tbl_imdt.KodeItem = tbl_item.KodeItem)
       WHERE
         (tbl_item.Tipe = '1') AND 
         (tbl_imhd.Tipe = 'RB') AND 
         (tbl_imhd.Tanggal BETWEEN startDate AND endDate) AND 
         (tbl_imdt.KodeItem = KodeItem) AND 
         (tbl_imhd.KantorTujuan = KodeKantor)
          
      -- REKAP PENJUALAN DGN RAKITAN --
      
      UNION ALL
      
      SELECT 
         0 AS Masuk,
         (GetJumlahSatuan(tbl_ikrakitan.KodeItemRakitan, tbl_ikrakitan.Satuan) * tbl_ikrakitan.Jumlah) * (GetJumlahSatuan(tbl_ikdt.KodeItem, tbl_ikdt.Satuan) * tbl_ikdt.Jumlah) AS Keluar
      FROM
         tbl_ikhd
         INNER JOIN tbl_ikdt ON (tbl_ikhd.NoTransaksi = tbl_ikdt.NoTransaksi)
         INNER JOIN tbl_ikrakitan ON (tbl_ikdt.IDDetail = tbl_ikrakitan.IDDetailTrs)
         INNER JOIN tbl_item ON (tbl_ikrakitan.KodeItemRakitan = tbl_item.KodeItem)
      WHERE
         (tbl_item.Tipe = '1') AND 
         (tbl_ikhd.Tipe <> 'RJ') AND
         (tbl_ikhd.Tanggal BETWEEN startDate AND endDate) AND 
         (tbl_ikrakitan.KodeItemRakitan = KodeItem) AND
         (tbl_ikhd.KantorDari = KodeKantor)

      UNION ALL
          
      -- REKAP RETUR JUAL DENGAN RAKITAN --
          
      SELECT 
        (GetJumlahSatuan(tbl_ikrakitan.KodeItemRakitan, tbl_ikrakitan.Satuan) * tbl_ikrakitan.Jumlah) * (GetJumlahSatuan(tbl_ikdt.KodeItem, tbl_ikdt.Satuan) * tbl_ikdt.Jumlah) AS Masuk,
        0 AS Keluar
      FROM
        tbl_ikhd
        INNER JOIN tbl_ikdt ON (tbl_ikhd.NoTransaksi = tbl_ikdt.NoTransaksi)
        INNER JOIN tbl_ikrakitan ON (tbl_ikdt.IDDetail = tbl_ikrakitan.IDDetailTrs)
        INNER JOIN tbl_item ON (tbl_ikrakitan.KodeItemRakitan = tbl_item.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_ikhd.Tipe = 'RJ') AND 
        (tbl_ikhd.Tanggal BETWEEN startDate AND endDate) AND 
        (tbl_ikrakitan.KodeItemRakitan = KodeItem) AND 
        (tbl_ikhd.KantorDari = KodeKantor)
          
      UNION ALL
          
      -- REKAP TRANSFER --
      SELECT 
        GetJumlahSatuan(tbl_itrdt.KodeItem, tbl_itrdt.Satuan) * tbl_itrdt.Jumlah AS Masuk,
        0 AS Keluar
      FROM
        tbl_itrhd
        INNER JOIN tbl_itrdt ON (tbl_itrhd.NoTransaksi = tbl_itrdt.NoTransaksi)
        INNER JOIN tbl_item ON (tbl_itrdt.KodeItem = tbl_item.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_itrhd.Tanggal BETWEEN startDate AND endDate) AND 
        (tbl_itrdt.KodeItem = KodeItem) AND 
        (tbl_itrhd.KantorTujuan = KodeKantor)

      UNION ALL
          
      -- REKAP TRANSFER --
          
      SELECT 0 AS Masuk, 
         GetJumlahSatuan(tbl_itrdt.KodeItem, tbl_itrdt.Satuan) * tbl_itrdt.Jumlah AS Keluar
      FROM
        tbl_itrhd
        INNER JOIN tbl_itrdt ON (tbl_itrhd.NoTransaksi = tbl_itrdt.NoTransaksi)
        INNER JOIN tbl_item ON (tbl_itrdt.KodeItem = tbl_item.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_itrhd.Tanggal BETWEEN startDate AND endDate) AND 
        (tbl_itrdt.KodeItem = KodeItem) AND 
        (tbl_itrhd.KantorDari = KodeKantor)     
          
     
                      
    ) AS tbl_query_stok;
    
    jmlStok = jmlMasuk - jmlKeluar;
    
    IF jmlStok ISNULL THEN
       jmlStok = 0;
    END IF;
    
    RETURN jmlStok;
     
END;

 $$;


ALTER FUNCTION public.getstocksebelumopname(kodeitem character varying, kodekantor character varying, bulan numeric, tahun numeric) OWNER TO sysi5adm;

--
-- Name: getstok_periode(character varying, character varying, timestamp without time zone, timestamp without time zone); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getstok_periode(pkodeitem character varying, pkodekantor character varying, ptglawal timestamp without time zone, ptglakhir timestamp without time zone) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  

    jmlMasuk NUMERIC DEFAULT 0;
    jmlKeluar NUMERIC DEFAULT 0;
    jmlStok NUMERIC DEFAULT 0;
        
    --startDate timestamp without time zone;
         
BEGIN

    -- 2017-06-28 -- fungsi untuk opname --
    -- untuk mendapatkan stok perperiode --
    -- awal harus set dari awal periode akuntansi --
    -- akhir bisa ditentukan --
    
  
    --startDate = tglawal; 
   
    
    SELECT SUM(Masuk) , SUM(Keluar)  INTO jmlMasuk, jmlKeluar FROM 
    (

       -- REKAP SALDO AWAL ITEM MASA AKUNTANSI --                
       -- 19/02/16 --
       SELECT 
          GetJumlahSatuan(tbl_item_sa.KodeItem, tbl_item_sa.Satuan) * tbl_item_sa.Jumlah AS Masuk,
          0 AS Keluar
       FROM
         tbl_item_sa         
         INNER JOIN tbl_item ON (tbl_item_sa.KodeItem = tbl_item.KodeItem)
       WHERE
         (tbl_item.Tipe IN ('1','3')) AND 
         (tbl_item_sa.Tipe IN ('SA')) AND 
         (tbl_item_sa.Tanggal BETWEEN ptglawal AND ptglakhir) AND 
         (tbl_item_sa.kodeitem = pkodeitem) AND 
         (tbl_item_sa.kodekantor = pkodekantor)

       
       UNION ALL
       

           
       -- REKAP PEMBELIAN --
                  
       SELECT 
           GetJumlahSatuan(tbl_imdt.KodeItem, tbl_imdt.Satuan) * tbl_imdt.Jumlah AS Masuk,
           0 AS Keluar
       FROM
          tbl_imhd
          INNER JOIN tbl_imdt ON (tbl_imhd.NoTransaksi = tbl_imdt.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_imdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_imhd.Tipe NOT IN ('RB', 'RKI')) AND 
          (tbl_imhd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
          (tbl_imdt.kodeitem = pkodeitem) AND 
          (tbl_imhd.KantorTujuan = pkodekantor)


       UNION ALL
          
       -- REKAP RETUR BELI --
          
       SELECT 
         0 AS Masuk,
         GetJumlahSatuan(tbl_imdt.KodeItem, tbl_imdt.Satuan) * tbl_imdt.Jumlah AS Keluar
       FROM
         tbl_imhd
         INNER JOIN tbl_imdt ON (tbl_imhd.NoTransaksi = tbl_imdt.NoTransaksi)
         INNER JOIN tbl_item ON (tbl_imdt.KodeItem = tbl_item.KodeItem)
       WHERE
         (tbl_item.Tipe IN ('1','3')) AND 
         (tbl_imhd.Tipe IN ('RB','RKI')) AND 
         (tbl_imhd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
         (tbl_imdt.kodeitem = pkodeitem) AND 
         (tbl_imhd.KantorTujuan = pkodekantor)
                       
       UNION ALL
               
       -- REKAP RETUR JUAL --
          
       SELECT 
          GetJumlahSatuan(tbl_ikdt.KodeItem, tbl_ikdt.Satuan) * tbl_ikdt.Jumlah AS Masuk,
          0 AS Keluar
       FROM
          tbl_ikdt
          INNER JOIN tbl_ikhd ON (tbl_ikdt.NoTransaksi = tbl_ikhd.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_ikdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_ikhd.Tipe IN ('RJ','RKO')) AND 
          (tbl_ikhd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
          (tbl_ikdt.kodeitem = pkodeitem) AND 
          (tbl_ikhd.KantorDari = pkodekantor)               
          
       UNION ALL

	-- REKAP TUKAR TAMBAH IN --
          
       SELECT 
          GetJumlahSatuan(tbl_itktdt.KodeItem, tbl_itktdt.Satuan) * tbl_itktdt.Jumlah AS Masuk,
          0 AS Keluar
       FROM
          tbl_itktdt
          INNER JOIN tbl_itkthd ON (tbl_itktdt.NoTransaksi = tbl_itkthd.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_itktdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_itkthd.Tipe IN ('TKT')) AND 
	  (tbl_itktdt.jenis = 'IN') AND
          (tbl_itkthd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
          (tbl_itktdt.kodeitem = pkodeitem) AND 
          (tbl_itkthd.KantorDari = pkodekantor)               
          
       UNION ALL

       -- REKAP TUKAR TAMBAH OUT --
          
       SELECT 
          0 AS Masuk,
          GetJumlahSatuan(tbl_itktdt.KodeItem, tbl_itktdt.Satuan) * tbl_itktdt.Jumlah AS Keluar
       FROM
          tbl_itktdt
          INNER JOIN tbl_itkthd ON (tbl_itktdt.NoTransaksi = tbl_itkthd.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_itktdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_itkthd.Tipe IN ('TKT')) AND 
	  (tbl_itktdt.jenis = 'OUT') AND
          (tbl_itkthd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
          (tbl_itktdt.kodeitem = pkodeitem) AND 
          (tbl_itkthd.KantorDari = pkodekantor)               
          
       UNION ALL
          
       -- REKAP PENJUALAN --
              
       SELECT 
         0 AS Masuk,
         GetJumlahSatuan(tbl_ikdt.KodeItem, tbl_ikdt.Satuan) * tbl_ikdt.Jumlah AS Keluar
       FROM
         tbl_ikdt
         INNER JOIN tbl_ikhd ON (tbl_ikdt.NoTransaksi = tbl_ikhd.NoTransaksi)
         INNER JOIN tbl_item ON (tbl_ikdt.KodeItem = tbl_item.KodeItem)
       WHERE
         (tbl_item.Tipe IN ('1','3')) AND 
         (tbl_ikhd.Tipe NOT IN ('RJ','RKO','PR')) AND 
         (tbl_ikhd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
         (tbl_ikdt.kodeitem = pkodeitem) AND 
         (tbl_ikhd.KantorDari = pkodekantor)               

                   
      UNION ALL

      -- REKAP PROSES RAKITAN --
      SELECT 
         0 AS Masuk,
         (GetJumlahSatuan(tbl_ikrakitan.KodeItemRakitan, tbl_ikrakitan.Satuan) * tbl_ikrakitan.Jumlah) * (GetJumlahSatuan(tbl_ikdt.KodeItem, tbl_ikdt.Satuan) * tbl_ikdt.Jumlah) AS Keluar
      FROM
         tbl_ikhd
         INNER JOIN tbl_ikdt ON (tbl_ikhd.NoTransaksi = tbl_ikdt.NoTransaksi)
         INNER JOIN tbl_ikrakitan ON (tbl_ikdt.IDDetail = tbl_ikrakitan.IDDetailTrs)
         INNER JOIN tbl_item ON (tbl_ikrakitan.KodeItemRakitan = tbl_item.KodeItem)
      WHERE
         (tbl_item.Tipe = '1') AND 
         --(tbl_ikhd.Tipe NOT IN ('RJ','RKO')) AND
         (tbl_ikhd.Tipe IN ('PR')) AND
         (tbl_ikhd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
         (tbl_ikrakitan.KodeItemRakitan = pkodeitem) AND
         (tbl_ikhd.KantorDari = pkodekantor)

      UNION ALL
          
      -- REKAP RETUR JUAL DENGAN RAKITAN -- << deleted <<
                        
      -- REKAP TRANSFER --
      SELECT 
        GetJumlahSatuan(tbl_itrdt.KodeItem, tbl_itrdt.Satuan) * tbl_itrdt.Jumlah AS Masuk,
        0 AS Keluar
      FROM
        tbl_itrhd
        INNER JOIN tbl_itrdt ON (tbl_itrhd.NoTransaksi = tbl_itrdt.NoTransaksi)
        INNER JOIN tbl_item ON (tbl_itrdt.KodeItem = tbl_item.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_itrhd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
        (tbl_itrdt.kodeitem = pkodeitem) AND 
        (tbl_itrhd.KantorTujuan = pkodekantor)

      UNION ALL
          
      -- REKAP TRANSFER --
          
      SELECT 0 AS Masuk, 
         GetJumlahSatuan(tbl_itrdt.KodeItem, tbl_itrdt.Satuan) * tbl_itrdt.Jumlah AS Keluar
      FROM
        tbl_itrhd
        INNER JOIN tbl_itrdt ON (tbl_itrhd.NoTransaksi = tbl_itrdt.NoTransaksi)
        INNER JOIN tbl_item ON (tbl_itrdt.KodeItem = tbl_item.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_itrhd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
        (tbl_itrdt.kodeitem = pkodeitem) AND 
        (tbl_itrhd.KantorDari = pkodekantor)     
          
      UNION ALL
          
      -- REKAP OPNAME : PLUS --
          
      SELECT 
        GetJumlahSatuan(tbl_itemopname.KodeItem, tbl_itemopname.Satuan) * tbl_itemopname.JmlSelisih AS Masuk,
        0 AS Keluar
      FROM
        tbl_item
        INNER JOIN tbl_itemopname ON (tbl_item.KodeItem = tbl_itemopname.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_itemopname.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
        (tbl_itemopname.kodeitem = pkodeitem) AND 
        (tbl_itemopname.KodeKantor = pkodekantor) AND 
        (tbl_itemopname.JmlSelisih > 0)
          
      UNION ALL
      
      -- REKAP OPNAME : MINUS --
          
      SELECT 
        0 AS Masuk, 
        ABS(GetJumlahSatuan(tbl_itemopname.KodeItem, tbl_itemopname.Satuan) * tbl_itemopname.JmlSelisih) AS Keluar
      FROM
        tbl_item
        INNER JOIN tbl_itemopname ON (tbl_item.KodeItem = tbl_itemopname.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_itemopname.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
        (tbl_itemopname.kodeitem = pkodeitem) AND 
        (tbl_itemopname.KodeKantor = pkodekantor) AND 
        (tbl_itemopname.JmlSelisih < 0) 
                 
    ) AS tbl_query_stok;
    
    jmlStok = jmlMasuk - jmlKeluar;
    
    IF jmlStok ISNULL THEN
       jmlStok = 0;
    END IF;
    
    RETURN jmlStok;
     
END;

 $$;


ALTER FUNCTION public.getstok_periode(pkodeitem character varying, pkodekantor character varying, ptglawal timestamp without time zone, ptglakhir timestamp without time zone) OWNER TO sysi5adm;

--
-- Name: getstok_periode_v3(character varying, character varying, timestamp without time zone, timestamp without time zone); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getstok_periode_v3(pkodeitem character varying, pkodekantor character varying, ptglawal timestamp without time zone, ptglakhir timestamp without time zone) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  

    jmlMasuk NUMERIC DEFAULT 0;
    jmlKeluar NUMERIC DEFAULT 0;
    jmlStok NUMERIC DEFAULT 0;
        
    --startDate timestamp without time zone;
         
BEGIN

    -- 2017-06-28 -- fungsi untuk opname --
    -- untuk mendapatkan stok perperiode --
    -- awal harus set dari awal periode akuntansi --
    -- akhir bisa ditentukan --
    
  
    --startDate = tglawal; 
    -- UPDATE: #U1 22.04.19 aktifkan jmlkonversi dan ROUND untuk Masuk, Keluar --
   
    
    SELECT SUM(ROUND(Masuk,3)) , SUM(ROUND(Keluar,3))  INTO jmlMasuk, jmlKeluar FROM 
    (

       -- REKAP SALDO AWAL ITEM MASA AKUNTANSI --                
       -- 19/02/16 --
       SELECT 
          tbl_item_sa.jmlkonversi * tbl_item_sa.Jumlah AS Masuk,
          0 AS Keluar
       FROM
         tbl_item_sa         
         INNER JOIN tbl_item ON (tbl_item_sa.KodeItem = tbl_item.KodeItem)
       WHERE
         (tbl_item.Tipe IN ('1','3')) AND 
         (tbl_item_sa.Tipe IN ('SA')) AND 
         (tbl_item_sa.Tanggal BETWEEN ptglawal AND ptglakhir) AND 
         (tbl_item_sa.kodeitem = pkodeitem) AND 
         (tbl_item_sa.kodekantor = pkodekantor)

       
       UNION ALL
       

           
       -- REKAP PEMBELIAN --
                  
       SELECT 
           tbl_imdt.jmlkonversi * tbl_imdt.Jumlah AS Masuk,
           0 AS Keluar
       FROM
          tbl_imhd
          INNER JOIN tbl_imdt ON (tbl_imhd.NoTransaksi = tbl_imdt.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_imdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_imhd.Tipe NOT IN ('RB', 'RKI')) AND 
          (tbl_imhd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
          (tbl_imdt.kodeitem = pkodeitem) AND 
          (tbl_imhd.KantorTujuan = pkodekantor)


       UNION ALL
          
       -- REKAP RETUR BELI --
          
       SELECT 
         0 AS Masuk,
         tbl_imdt.jmlkonversi * tbl_imdt.Jumlah AS Keluar
       FROM
         tbl_imhd
         INNER JOIN tbl_imdt ON (tbl_imhd.NoTransaksi = tbl_imdt.NoTransaksi)
         INNER JOIN tbl_item ON (tbl_imdt.KodeItem = tbl_item.KodeItem)
       WHERE
         (tbl_item.Tipe IN ('1','3')) AND 
         (tbl_imhd.Tipe IN ('RB','RKI')) AND 
         (tbl_imhd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
         (tbl_imdt.kodeitem = pkodeitem) AND 
         (tbl_imhd.KantorTujuan = pkodekantor)
                       
       UNION ALL
               
       -- REKAP RETUR JUAL --
          
       SELECT 
          tbl_ikdt.jmlkonversi * tbl_ikdt.Jumlah AS Masuk,
          0 AS Keluar
       FROM
          tbl_ikdt
          INNER JOIN tbl_ikhd ON (tbl_ikdt.NoTransaksi = tbl_ikhd.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_ikdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_ikhd.Tipe IN ('RJ','RKO')) AND 
          (tbl_ikhd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
          (tbl_ikdt.kodeitem = pkodeitem) AND 
          (tbl_ikhd.KantorDari = pkodekantor)               
          
       UNION ALL

	-- REKAP TUKAR TAMBAH IN --
          
       SELECT 
          tbl_itktdt.jmlkonversi * tbl_itktdt.Jumlah AS Masuk,
          0 AS Keluar
       FROM
          tbl_itktdt
          INNER JOIN tbl_itkthd ON (tbl_itktdt.NoTransaksi = tbl_itkthd.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_itktdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_itkthd.Tipe IN ('TKT')) AND 
	  (tbl_itktdt.jenis = 'IN') AND
          (tbl_itkthd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
          (tbl_itktdt.kodeitem = pkodeitem) AND 
          (tbl_itkthd.KantorDari = pkodekantor)               
          
       UNION ALL

       -- REKAP TUKAR TAMBAH OUT --
          
       SELECT 
          0 AS Masuk,
          tbl_itktdt.jmlkonversi * tbl_itktdt.Jumlah AS Keluar
       FROM
          tbl_itktdt
          INNER JOIN tbl_itkthd ON (tbl_itktdt.NoTransaksi = tbl_itkthd.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_itktdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_itkthd.Tipe IN ('TKT')) AND 
	  (tbl_itktdt.jenis = 'OUT') AND
          (tbl_itkthd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
          (tbl_itktdt.kodeitem = pkodeitem) AND 
          (tbl_itkthd.KantorDari = pkodekantor)               
          
       UNION ALL
          
       -- REKAP PENJUALAN --
              
       SELECT 
         0 AS Masuk,
         tbl_ikdt.jmlkonversi * tbl_ikdt.Jumlah AS Keluar
       FROM
         tbl_ikdt
         INNER JOIN tbl_ikhd ON (tbl_ikdt.NoTransaksi = tbl_ikhd.NoTransaksi)
         INNER JOIN tbl_item ON (tbl_ikdt.KodeItem = tbl_item.KodeItem)
       WHERE
         (tbl_item.Tipe IN ('1','3')) AND 
         (tbl_ikhd.Tipe NOT IN ('RJ','RKO','PR')) AND 
         (tbl_ikhd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
         (tbl_ikdt.kodeitem = pkodeitem) AND 
         (tbl_ikhd.KantorDari = pkodekantor)               

                   
      UNION ALL

      -- REKAP PROSES RAKITAN --
      SELECT 
         0 AS Masuk,
         (tbl_ikrakitan.jmlkonversi * tbl_ikrakitan.Jumlah) * (tbl_ikdt.jmlkonversi * tbl_ikdt.Jumlah) AS Keluar
      FROM
         tbl_ikhd
         INNER JOIN tbl_ikdt ON (tbl_ikhd.NoTransaksi = tbl_ikdt.NoTransaksi)
         INNER JOIN tbl_ikrakitan ON (tbl_ikdt.IDDetail = tbl_ikrakitan.IDDetailTrs)
         INNER JOIN tbl_item ON (tbl_ikrakitan.KodeItemRakitan = tbl_item.KodeItem)
      WHERE
         (tbl_item.Tipe = '1') AND 
         --(tbl_ikhd.Tipe NOT IN ('RJ','RKO')) AND
         (tbl_ikhd.Tipe IN ('PR')) AND
         (tbl_ikhd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
         (tbl_ikrakitan.KodeItemRakitan = pkodeitem) AND
         (tbl_ikhd.KantorDari = pkodekantor)

      UNION ALL
          
      -- REKAP RETUR JUAL DENGAN RAKITAN -- << deleted <<
                        
      -- REKAP TRANSFER --
      SELECT 
        tbl_itrdt.jmlkonversi * tbl_itrdt.Jumlah AS Masuk,
        0 AS Keluar
      FROM
        tbl_itrhd
        INNER JOIN tbl_itrdt ON (tbl_itrhd.NoTransaksi = tbl_itrdt.NoTransaksi)
        INNER JOIN tbl_item ON (tbl_itrdt.KodeItem = tbl_item.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_itrhd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
        (tbl_itrdt.kodeitem = pkodeitem) AND 
        (tbl_itrhd.KantorTujuan = pkodekantor)

      UNION ALL
          
      -- REKAP TRANSFER --
          
      SELECT 0 AS Masuk, 
         tbl_itrdt.jmlkonversi * tbl_itrdt.Jumlah AS Keluar
      FROM
        tbl_itrhd
        INNER JOIN tbl_itrdt ON (tbl_itrhd.NoTransaksi = tbl_itrdt.NoTransaksi)
        INNER JOIN tbl_item ON (tbl_itrdt.KodeItem = tbl_item.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_itrhd.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
        (tbl_itrdt.kodeitem = pkodeitem) AND 
        (tbl_itrhd.KantorDari = pkodekantor)     
          
      UNION ALL
          
      -- REKAP OPNAME : PLUS --
      -- Opname Pasti 1 Nilai jmlkonversinya --        
      SELECT 
	1 * tbl_itemopname.JmlSelisih AS Masuk,
        --tbl_itemopname.jmlkonversi * tbl_itemopname.JmlSelisih AS Masuk,
        0 AS Keluar
      FROM
        tbl_item
        INNER JOIN tbl_itemopname ON (tbl_item.KodeItem = tbl_itemopname.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_itemopname.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
        (tbl_itemopname.kodeitem = pkodeitem) AND 
        (tbl_itemopname.KodeKantor = pkodekantor) AND 
        (tbl_itemopname.JmlSelisih > 0)
          
      UNION ALL
      
      -- REKAP OPNAME : MINUS --
      -- Opname Pasti 1 Nilai jmlkonversinya --    
      SELECT 
        0 AS Masuk, 
        ABS(1 * tbl_itemopname.JmlSelisih) AS Keluar
        --ABS(tbl_itemopname.jmlkonversi * tbl_itemopname.JmlSelisih) AS Keluar
      FROM
        tbl_item
        INNER JOIN tbl_itemopname ON (tbl_item.KodeItem = tbl_itemopname.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_itemopname.Tanggal BETWEEN ptglawal AND ptglakhir ) AND 
        (tbl_itemopname.kodeitem = pkodeitem) AND 
        (tbl_itemopname.KodeKantor = pkodekantor) AND 
        (tbl_itemopname.JmlSelisih < 0) 
                 
    ) AS tbl_query_stok;
    
    jmlStok = jmlMasuk - jmlKeluar;
    
    IF jmlStok ISNULL THEN
       jmlStok = 0;
    END IF;
    
    RETURN jmlStok;
     
END;

 $$;


ALTER FUNCTION public.getstok_periode_v3(pkodeitem character varying, pkodekantor character varying, ptglawal timestamp without time zone, ptglakhir timestamp without time zone) OWNER TO sysi5adm;

--
-- Name: getstokakhir(character varying, character varying, timestamp without time zone); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getstokakhir(pkodeitem character varying, pkodekantor character varying, tglawal timestamp without time zone) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  

    jmlMasuk NUMERIC DEFAULT 0;
    jmlKeluar NUMERIC DEFAULT 0;
    jmlStok NUMERIC DEFAULT 0;
        
    startDate timestamp without time zone;
         
BEGIN

    -- fungsi ini untuk menghitung sisa stok per barang --
    -- dipanggil dari menu perbaikan stok, melalui sub : updatestok --
    -- 
    ---17/12/13--- ugi
    ---19/02/16--- cok edit pada saldo awal, salo awal item saat ini disimpan di tbl_item_sa
    ---10/06/16--- update parameter
    ---12/06/18--- update tipe item 3 untuk transfer
    ---19/06/18--- tambah tipe TRBCIMPRJ 	
  
    startDate = tglawal; 
   
    
    SELECT SUM(Masuk) , SUM(Keluar)  INTO jmlMasuk, jmlKeluar FROM 
    (

       -- REKAP SALDO AWAL ITEM MASA AKUNTANSI --                
       -- 19/02/16 --
       SELECT 
          GetJumlahSatuan(tbl_item_sa.KodeItem, tbl_item_sa.Satuan) * tbl_item_sa.Jumlah AS Masuk,
          0 AS Keluar
       FROM
         tbl_item_sa         
         INNER JOIN tbl_item ON (tbl_item_sa.KodeItem = tbl_item.KodeItem)
       WHERE
         (tbl_item.Tipe IN ('1','3')) AND 
         (tbl_item_sa.Tipe IN ('SA')) AND 
         (tbl_item_sa.Tanggal >= startDate ) AND 
         (tbl_item_sa.kodeitem = pkodeitem) AND 
         (tbl_item_sa.kodekantor = pkodekantor)

       
       UNION ALL
       

           
       -- REKAP PEMBELIAN --
                  
       SELECT 
           GetJumlahSatuan(tbl_imdt.KodeItem, tbl_imdt.Satuan) * tbl_imdt.Jumlah AS Masuk,
           0 AS Keluar
       FROM
          tbl_imhd
          INNER JOIN tbl_imdt ON (tbl_imhd.NoTransaksi = tbl_imdt.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_imdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_imhd.Tipe NOT IN ('RB', 'RKI')) AND 
          (tbl_imhd.Tanggal >= startDate ) AND 
          (tbl_imdt.kodeitem = pkodeitem) AND 
          (tbl_imhd.KantorTujuan = pkodekantor)


       UNION ALL
          
       -- REKAP RETUR BELI --
          
       SELECT 
         0 AS Masuk,
         GetJumlahSatuan(tbl_imdt.KodeItem, tbl_imdt.Satuan) * tbl_imdt.Jumlah AS Keluar
       FROM
         tbl_imhd
         INNER JOIN tbl_imdt ON (tbl_imhd.NoTransaksi = tbl_imdt.NoTransaksi)
         INNER JOIN tbl_item ON (tbl_imdt.KodeItem = tbl_item.KodeItem)
       WHERE
         (tbl_item.Tipe IN ('1','3')) AND 
         (tbl_imhd.Tipe IN ('RB','RKI')) AND 
         (tbl_imhd.Tanggal >= startDate ) AND 
         (tbl_imdt.kodeitem = pkodeitem) AND 
         (tbl_imhd.KantorTujuan = pkodekantor)
                       
       UNION ALL
               
       -- REKAP RETUR JUAL --
          
       SELECT 
          GetJumlahSatuan(tbl_ikdt.KodeItem, tbl_ikdt.Satuan) * tbl_ikdt.Jumlah AS Masuk,
          0 AS Keluar
       FROM
          tbl_ikdt
          INNER JOIN tbl_ikhd ON (tbl_ikdt.NoTransaksi = tbl_ikhd.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_ikdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_ikhd.Tipe IN ('RJ','RKO','TRBCIMPRJ')) AND 
          (tbl_ikhd.Tanggal >= startDate ) AND 
          (tbl_ikdt.kodeitem = pkodeitem) AND 
          (tbl_ikhd.KantorDari = pkodekantor)               
          
       UNION ALL

	-- REKAP TUKAR TAMBAH IN --
          
       SELECT 
          GetJumlahSatuan(tbl_itktdt.KodeItem, tbl_itktdt.Satuan) * tbl_itktdt.Jumlah AS Masuk,
          0 AS Keluar
       FROM
          tbl_itktdt
          INNER JOIN tbl_itkthd ON (tbl_itktdt.NoTransaksi = tbl_itkthd.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_itktdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_itkthd.Tipe IN ('TKT')) AND 
					(tbl_itktdt.jenis = 'IN') AND
          (tbl_itkthd.Tanggal >= startDate ) AND 
          (tbl_itktdt.kodeitem = pkodeitem) AND 
          (tbl_itkthd.KantorDari = pkodekantor)               
          
       UNION ALL

       -- REKAP TUKAR TAMBAH OUT --
          
       SELECT 
          0 AS Masuk,
          GetJumlahSatuan(tbl_itktdt.KodeItem, tbl_itktdt.Satuan) * tbl_itktdt.Jumlah AS Keluar
       FROM
          tbl_itktdt
          INNER JOIN tbl_itkthd ON (tbl_itktdt.NoTransaksi = tbl_itkthd.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_itktdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_itkthd.Tipe IN ('TKT')) AND 
					(tbl_itktdt.jenis = 'OUT') AND
          (tbl_itkthd.Tanggal >= startDate ) AND 
          (tbl_itktdt.kodeitem = pkodeitem) AND 
          (tbl_itkthd.KantorDari = pkodekantor)               
          
       UNION ALL
          
       -- REKAP PENJUALAN --
              
       SELECT 
         0 AS Masuk,
         GetJumlahSatuan(tbl_ikdt.KodeItem, tbl_ikdt.Satuan) * tbl_ikdt.Jumlah AS Keluar
       FROM
         tbl_ikdt
         INNER JOIN tbl_ikhd ON (tbl_ikdt.NoTransaksi = tbl_ikhd.NoTransaksi)
         INNER JOIN tbl_item ON (tbl_ikdt.KodeItem = tbl_item.KodeItem)
       WHERE
         (tbl_item.Tipe IN ('1','3')) AND 
         (tbl_ikhd.Tipe NOT IN ('RJ','RKO','PR','TRBCIMPRJ')) AND 
         (tbl_ikhd.Tanggal >= startDate ) AND 
         (tbl_ikdt.kodeitem = pkodeitem) AND 
         (tbl_ikhd.KantorDari = pkodekantor)               

                   
      UNION ALL

      -- REKAP PROSES RAKITAN --
      SELECT 
         0 AS Masuk,
         (GetJumlahSatuan(tbl_ikrakitan.KodeItemRakitan, tbl_ikrakitan.Satuan) * tbl_ikrakitan.Jumlah) * (GetJumlahSatuan(tbl_ikdt.KodeItem, tbl_ikdt.Satuan) * tbl_ikdt.Jumlah) AS Keluar
      FROM
         tbl_ikhd
         INNER JOIN tbl_ikdt ON (tbl_ikhd.NoTransaksi = tbl_ikdt.NoTransaksi)
         INNER JOIN tbl_ikrakitan ON (tbl_ikdt.IDDetail = tbl_ikrakitan.IDDetailTrs)
         INNER JOIN tbl_item ON (tbl_ikrakitan.KodeItemRakitan = tbl_item.KodeItem)
      WHERE
         (tbl_item.Tipe = '1') AND 
         --(tbl_ikhd.Tipe NOT IN ('RJ','RKO')) AND
         (tbl_ikhd.Tipe IN ('PR')) AND
         (tbl_ikhd.Tanggal >= startDate ) AND 
         (tbl_ikrakitan.KodeItemRakitan = pkodeitem) AND
         (tbl_ikhd.KantorDari = pkodekantor)

      UNION ALL
          
      -- REKAP RETUR JUAL DENGAN RAKITAN -- << deleted <<
                        
      -- REKAP TRANSFER --
      SELECT 
        GetJumlahSatuan(tbl_itrdt.KodeItem, tbl_itrdt.Satuan) * tbl_itrdt.Jumlah AS Masuk,
        0 AS Keluar
      FROM
        tbl_itrhd
        INNER JOIN tbl_itrdt ON (tbl_itrhd.NoTransaksi = tbl_itrdt.NoTransaksi)
        INNER JOIN tbl_item ON (tbl_itrdt.KodeItem = tbl_item.KodeItem)
      WHERE
        (tbl_item.Tipe IN ('1','3')) AND -- FIX 12.06.18--
        (tbl_itrhd.Tanggal >= startDate ) AND 
        (tbl_itrdt.kodeitem = pkodeitem) AND 
        (tbl_itrhd.KantorTujuan = pkodekantor)

      UNION ALL
          
      -- REKAP TRANSFER --
          
      SELECT 0 AS Masuk, 
         GetJumlahSatuan(tbl_itrdt.KodeItem, tbl_itrdt.Satuan) * tbl_itrdt.Jumlah AS Keluar
      FROM
        tbl_itrhd
        INNER JOIN tbl_itrdt ON (tbl_itrhd.NoTransaksi = tbl_itrdt.NoTransaksi)
        INNER JOIN tbl_item ON (tbl_itrdt.KodeItem = tbl_item.KodeItem)
      WHERE
        (tbl_item.Tipe IN ('1','3')) AND -- FIX 12.06.18--
        (tbl_itrhd.Tanggal >= startDate ) AND 
        (tbl_itrdt.kodeitem = pkodeitem) AND 
        (tbl_itrhd.KantorDari = pkodekantor)     
          
      UNION ALL
          
      -- REKAP OPNAME : PLUS --
          
      SELECT 
        GetJumlahSatuan(tbl_itemopname.KodeItem, tbl_itemopname.Satuan) * tbl_itemopname.JmlSelisih AS Masuk,
        0 AS Keluar
      FROM
        tbl_item
        INNER JOIN tbl_itemopname ON (tbl_item.KodeItem = tbl_itemopname.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_itemopname.Tanggal >= startDate ) AND 
        (tbl_itemopname.kodeitem = pkodeitem) AND 
        (tbl_itemopname.KodeKantor = pkodekantor) AND 
        (tbl_itemopname.JmlSelisih > 0)
          
      UNION ALL
      
      -- REKAP OPNAME : MINUS --
          
      SELECT 
        0 AS Masuk, 
        ABS(GetJumlahSatuan(tbl_itemopname.KodeItem, tbl_itemopname.Satuan) * tbl_itemopname.JmlSelisih) AS Keluar
      FROM
        tbl_item
        INNER JOIN tbl_itemopname ON (tbl_item.KodeItem = tbl_itemopname.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_itemopname.Tanggal >= startDate ) AND 
        (tbl_itemopname.kodeitem = pkodeitem) AND 
        (tbl_itemopname.KodeKantor = pkodekantor) AND 
        (tbl_itemopname.JmlSelisih < 0) 
                 
    ) AS tbl_query_stok;
    
    jmlStok = jmlMasuk - jmlKeluar;
    
    IF jmlStok ISNULL THEN
       jmlStok = 0;
    END IF;
    
    RETURN jmlStok;
     
END;

 $$;


ALTER FUNCTION public.getstokakhir(pkodeitem character varying, pkodekantor character varying, tglawal timestamp without time zone) OWNER TO sysi5adm;

--
-- Name: getstokakhir_v3(character varying, character varying, timestamp without time zone); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION getstokakhir_v3(pkodeitem character varying, pkodekantor character varying, tglawal timestamp without time zone) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  

    jmlMasuk NUMERIC DEFAULT 0;
    jmlKeluar NUMERIC DEFAULT 0;
    jmlStok NUMERIC DEFAULT 0;
        
    startDate timestamp without time zone;
         
BEGIN

    -- fungsi ini untuk menghitung sisa stok per barang --
    -- dipanggil dari menu perbaikan stok, melalui sub : updatestok --
    -- 
    ---17/12/13--- ugi
    ---19/02/16--- cok edit pada saldo awal, salo awal item saat ini disimpan di tbl_item_sa
    ---10/06/16--- update parameter
    ---12/06/18--- update tipe item 3 untuk transfer
    ---19/06/18--- tambah tipe TRBCIMPRJ 	

    -- UPDATE: #U1 22.04.19 aktifkan jmlkonversi dan ROUND untuk Masuk, Keluar --
       
  
    startDate = tglawal; 
   
    
    SELECT SUM(ROUND(Masuk,3)) , SUM(ROUND(Keluar,3))  INTO jmlMasuk, jmlKeluar FROM 
    (

       -- REKAP SALDO AWAL ITEM MASA AKUNTANSI --                
       -- 19/02/16 --
       SELECT 
          tbl_item_sa.jmlkonversi * tbl_item_sa.Jumlah AS Masuk,
          0 AS Keluar
       FROM
         tbl_item_sa         
         INNER JOIN tbl_item ON (tbl_item_sa.KodeItem = tbl_item.KodeItem)
       WHERE
         (tbl_item.Tipe IN ('1','3')) AND 
         (tbl_item_sa.Tipe IN ('SA')) AND 
         (tbl_item_sa.Tanggal >= startDate ) AND 
         (tbl_item_sa.kodeitem = pkodeitem) AND 
         (tbl_item_sa.kodekantor = pkodekantor)

       
       UNION ALL
       

           
       -- REKAP PEMBELIAN --
                  
       SELECT 
           tbl_imdt.jmlkonversi * tbl_imdt.Jumlah AS Masuk,
           0 AS Keluar
       FROM
          tbl_imhd
          INNER JOIN tbl_imdt ON (tbl_imhd.NoTransaksi = tbl_imdt.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_imdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_imhd.Tipe NOT IN ('RB', 'RKI')) AND 
          (tbl_imhd.Tanggal >= startDate ) AND 
          (tbl_imdt.kodeitem = pkodeitem) AND 
          (tbl_imhd.KantorTujuan = pkodekantor)


       UNION ALL
          
       -- REKAP RETUR BELI --
          
       SELECT 
         0 AS Masuk,
         tbl_imdt.jmlkonversi * tbl_imdt.Jumlah AS Keluar
       FROM
         tbl_imhd
         INNER JOIN tbl_imdt ON (tbl_imhd.NoTransaksi = tbl_imdt.NoTransaksi)
         INNER JOIN tbl_item ON (tbl_imdt.KodeItem = tbl_item.KodeItem)
       WHERE
         (tbl_item.Tipe IN ('1','3')) AND 
         (tbl_imhd.Tipe IN ('RB','RKI')) AND 
         (tbl_imhd.Tanggal >= startDate ) AND 
         (tbl_imdt.kodeitem = pkodeitem) AND 
         (tbl_imhd.KantorTujuan = pkodekantor)
                       
       UNION ALL
               
       -- REKAP RETUR JUAL --
          
       SELECT 
          tbl_ikdt.jmlkonversi * tbl_ikdt.Jumlah AS Masuk,
          0 AS Keluar
       FROM
          tbl_ikdt
          INNER JOIN tbl_ikhd ON (tbl_ikdt.NoTransaksi = tbl_ikhd.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_ikdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_ikhd.Tipe IN ('RJ','RKO','TRBCIMPRJ')) AND 
          (tbl_ikhd.Tanggal >= startDate ) AND 
          (tbl_ikdt.kodeitem = pkodeitem) AND 
          (tbl_ikhd.KantorDari = pkodekantor)               
          
       UNION ALL

	-- REKAP TUKAR TAMBAH IN --
          
       SELECT 
          tbl_itktdt.jmlkonversi * tbl_itktdt.Jumlah AS Masuk,
          0 AS Keluar
       FROM
          tbl_itktdt
          INNER JOIN tbl_itkthd ON (tbl_itktdt.NoTransaksi = tbl_itkthd.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_itktdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_itkthd.Tipe IN ('TKT')) AND 
					(tbl_itktdt.jenis = 'IN') AND
          (tbl_itkthd.Tanggal >= startDate ) AND 
          (tbl_itktdt.kodeitem = pkodeitem) AND 
          (tbl_itkthd.KantorDari = pkodekantor)               
          
       UNION ALL

       -- REKAP TUKAR TAMBAH OUT --
          
       SELECT 
          0 AS Masuk,
          tbl_itktdt.jmlkonversi * tbl_itktdt.Jumlah AS Keluar
       FROM
          tbl_itktdt
          INNER JOIN tbl_itkthd ON (tbl_itktdt.NoTransaksi = tbl_itkthd.NoTransaksi)
          INNER JOIN tbl_item ON (tbl_itktdt.KodeItem = tbl_item.KodeItem)
       WHERE
          (tbl_item.Tipe IN ('1','3')) AND 
          (tbl_itkthd.Tipe IN ('TKT')) AND 
					(tbl_itktdt.jenis = 'OUT') AND
          (tbl_itkthd.Tanggal >= startDate ) AND 
          (tbl_itktdt.kodeitem = pkodeitem) AND 
          (tbl_itkthd.KantorDari = pkodekantor)               
          
       UNION ALL
          
       -- REKAP PENJUALAN --
              
       SELECT 
         0 AS Masuk,
         tbl_ikdt.jmlkonversi * tbl_ikdt.Jumlah AS Keluar
       FROM
         tbl_ikdt
         INNER JOIN tbl_ikhd ON (tbl_ikdt.NoTransaksi = tbl_ikhd.NoTransaksi)
         INNER JOIN tbl_item ON (tbl_ikdt.KodeItem = tbl_item.KodeItem)
       WHERE
         (tbl_item.Tipe IN ('1','3')) AND 
         (tbl_ikhd.Tipe NOT IN ('RJ','RKO','PR','TRBCIMPRJ')) AND 
         (tbl_ikhd.Tanggal >= startDate ) AND 
         (tbl_ikdt.kodeitem = pkodeitem) AND 
         (tbl_ikhd.KantorDari = pkodekantor)               

                   
      UNION ALL

      -- REKAP PROSES RAKITAN --
      SELECT 
         0 AS Masuk,
         (tbl_ikrakitan.jmlkonversi * tbl_ikrakitan.Jumlah) * (tbl_ikdt.jmlkonversi * tbl_ikdt.Jumlah) AS Keluar
      FROM
         tbl_ikhd
         INNER JOIN tbl_ikdt ON (tbl_ikhd.NoTransaksi = tbl_ikdt.NoTransaksi)
         INNER JOIN tbl_ikrakitan ON (tbl_ikdt.IDDetail = tbl_ikrakitan.IDDetailTrs)
         INNER JOIN tbl_item ON (tbl_ikrakitan.KodeItemRakitan = tbl_item.KodeItem)
      WHERE
         (tbl_item.Tipe = '1') AND 
         --(tbl_ikhd.Tipe NOT IN ('RJ','RKO')) AND
         (tbl_ikhd.Tipe IN ('PR')) AND
         (tbl_ikhd.Tanggal >= startDate ) AND 
         (tbl_ikrakitan.KodeItemRakitan = pkodeitem) AND
         (tbl_ikhd.KantorDari = pkodekantor)

      UNION ALL
          
      -- REKAP RETUR JUAL DENGAN RAKITAN -- << deleted <<
                        
      -- REKAP TRANSFER --
      SELECT 
        tbl_itrdt.jmlkonversi * tbl_itrdt.Jumlah AS Masuk,
        0 AS Keluar
      FROM
        tbl_itrhd
        INNER JOIN tbl_itrdt ON (tbl_itrhd.NoTransaksi = tbl_itrdt.NoTransaksi)
        INNER JOIN tbl_item ON (tbl_itrdt.KodeItem = tbl_item.KodeItem)
      WHERE
        (tbl_item.Tipe IN ('1','3')) AND -- FIX 12.06.18--
        (tbl_itrhd.Tanggal >= startDate ) AND 
        (tbl_itrdt.kodeitem = pkodeitem) AND 
        (tbl_itrhd.KantorTujuan = pkodekantor)

      UNION ALL
          
      -- REKAP TRANSFER --
          
      SELECT 0 AS Masuk, 
         tbl_itrdt.jmlkonversi * tbl_itrdt.Jumlah AS Keluar
      FROM
        tbl_itrhd
        INNER JOIN tbl_itrdt ON (tbl_itrhd.NoTransaksi = tbl_itrdt.NoTransaksi)
        INNER JOIN tbl_item ON (tbl_itrdt.KodeItem = tbl_item.KodeItem)
      WHERE
        (tbl_item.Tipe IN ('1','3')) AND -- FIX 12.06.18--
        (tbl_itrhd.Tanggal >= startDate ) AND 
        (tbl_itrdt.kodeitem = pkodeitem) AND 
        (tbl_itrhd.KantorDari = pkodekantor)     
          
      UNION ALL
          
      -- REKAP OPNAME : PLUS --
      -- Opname Pasti 1 nilai untuk jmlkonversi --        
      SELECT 
	1 * tbl_itemopname.JmlSelisih AS Masuk,
        --tbl_itemopname.jmlkonversi * tbl_itemopname.JmlSelisih AS Masuk,
        0 AS Keluar
      FROM
        tbl_item
        INNER JOIN tbl_itemopname ON (tbl_item.KodeItem = tbl_itemopname.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_itemopname.Tanggal >= startDate ) AND 
        (tbl_itemopname.kodeitem = pkodeitem) AND 
        (tbl_itemopname.KodeKantor = pkodekantor) AND 
        (tbl_itemopname.JmlSelisih > 0)
          
      UNION ALL
      
      -- REKAP OPNAME : MINUS --
      -- Opname Pasti 1 nilai untuk jmlkonversi --    
      SELECT 
        0 AS Masuk, 
        ABS( 1 * tbl_itemopname.JmlSelisih) AS Keluar 
        --ABS(tbl_itemopname.jmlkonversi * tbl_itemopname.JmlSelisih) AS Keluar
      FROM
        tbl_item
        INNER JOIN tbl_itemopname ON (tbl_item.KodeItem = tbl_itemopname.KodeItem)
      WHERE
        (tbl_item.Tipe = '1') AND 
        (tbl_itemopname.Tanggal >= startDate ) AND 
        (tbl_itemopname.kodeitem = pkodeitem) AND 
        (tbl_itemopname.KodeKantor = pkodekantor) AND 
        (tbl_itemopname.JmlSelisih < 0) 
                 
    ) AS tbl_query_stok;
    
    jmlStok = jmlMasuk - jmlKeluar;
    
    IF jmlStok ISNULL THEN
       jmlStok = 0;
    END IF;
    
    RETURN jmlStok;
     
END;

 $$;


ALTER FUNCTION public.getstokakhir_v3(pkodeitem character varying, pkodekantor character varying, tglawal timestamp without time zone) OWNER TO sysi5adm;

--
-- Name: gettipemu(character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION gettipemu(smatauang character varying) RETURNS character varying
    LANGUAGE plpgsql
    AS $$
DECLARE
  stipe VARCHAR(50);
BEGIN
    
    SELECT tipe INTO stipe FROM tbl_matauang WHERE matauang = smatauang;

    RETURN stipe;
END;

 $$;


ALTER FUNCTION public.gettipemu(smatauang character varying) OWNER TO sysi5adm;

--
-- Name: hitungrate(character varying, numeric, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hitungrate(mu_trs character varying, rate_trs numeric, nilai_trs numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
    DECLARE dhasil NUMERIC;
    DECLARE tipemu VARCHAR(5);
BEGIN

	SELECT tipe INTO tipemu
	FROM tbl_matauang WHERE matauang = mu_trs;

	IF (tipemu = 'x') OR (tipemu = '') THEN -- tipe x maka akan dibagi --

		dhasil = ROUND(nilai_trs / rate_trs, pdesdigit);
		
	ELSEIF (tipemu = '/') THEN -- tipe x maka akan dikali --

		dhasil = ROUND(nilai_trs * rate_trs, pdesdigit);
		
	END IF;
	
	
RETURN dhasil;
END;
$$;


ALTER FUNCTION public.hitungrate(mu_trs character varying, rate_trs numeric, nilai_trs numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: hitungrate_btipe(character varying, numeric, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hitungrate_btipe(tipemu character varying, rate_trs numeric, nilai_trs numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
    DECLARE dhasil NUMERIC;   
BEGIN
	
	IF (tipemu = 'x') OR (tipemu = '') THEN -- tipe x maka akan dibagi --

		dhasil = ROUND(nilai_trs / rate_trs, pdesdigit);
		
	ELSEIF (tipemu = '/') THEN -- tipe x maka akan dikali --

		dhasil = ROUND(nilai_trs * rate_trs, pdesdigit);
		
	END IF;
	
	
RETURN dhasil;
END;
$$;


ALTER FUNCTION public.hitungrate_btipe(tipemu character varying, rate_trs numeric, nilai_trs numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: hpp_ik(character varying, character varying, timestamp without time zone, character varying, character varying, character varying, numeric, character varying, integer, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik(pidtrs character varying, pnotrs character varying, ptanggal timestamp without time zone, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer, ptransfer integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  shppsys   VARCHAR;
  icntdt    INTEGER;
  siddtpk   VARCHAR;
  davghd    NUMERIC;
  
  done 	    INT DEFAULT 0;
  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
	dsisastok_konsi NUMERIC;
  djmltransfer NUMERIC;
  djmllama  NUMERIC;
  djmlretur NUMERIC;
  djmlretur2 NUMERIC;
  diretur NUMERIC;
  djmlkotagih NUMERIC;
  dtransferlaku NUMERIC;
  
  dtotalhpp NUMERIC;
  
BEGIN
	
	-- newdb 6 --
	
	-- by ck. 8.12.15 update agar fungsi dapat memberikan return akhir total hpp --
	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
	-- by ugi. 15.02.17 
	-- simpan nilai jml retur dan jml tagih sebelumnya untuk disimpan kembali ke tbl_item_ik <*BATAL
	-- diganti hanya isi pesan jmltagih
	-- by ugi 15.6.17
	-- split trs standar dan konsi, dan perbaikan transfer
	
	dtotalhpp = 0;
	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	sstdasar  = getitemsatuandasar(pkodeitem);

	djmldasar = ROUND(djmldasar, pdesdigit);

	SELECT tbl_item.hppsys INTO shppsys
	FROM tbl_item
	WHERE tbl_item.kodeitem = pkodeitem;

	-- cek stok dulu --
	-- add by ugi 22.2.17 cek jmltransfer --
	
	---IM---
	SELECT COALESCE(SUM(COALESCE(tbl_item_im.sisa, 0)),0) AS sisa,-- COALESCE(SUM(COALESCE(tbl_item_im.rekeluar, 0)),0) AS rekeluar,
	COALESCE(SUM(COALESCE(tbl_item_im.sisa_konsi, 0)),0) INTO dsisastok, dsisastok_konsi	
	FROM tbl_item_im 
	WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.kodekantor = pkantor) AND (tbl_item_im.tanggal < ptanggal);--tambah cek tanggal 

	-- add 23.2.17 cek transfer hanya untuk yg bukan transaksi transfer item --
	djmltransfer = 0;
	IF (ptransfer) = 0 THEN

		SELECT COALESCE(SUM(COALESCE(tbl_item_im.transfer, 0)),0) AS transfer INTO djmltransfer	
		FROM tbl_item_im 
		WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.kodekantor = pkantor) AND (tbl_item_im.tanggal < ptanggal); --tambah cek tanggal 

	END IF;
	---IM---

	---IK--- modif dwita , tambah cek tanggal 
	SELECT COALESCE(SUM(COALESCE(tbl_item_ik.jumlahdasar, 0)),0), 
	COALESCE(SUM(COALESCE(tbl_item_ik.jmlretur, 0)),0),
	COALESCE(SUM(COALESCE(tbl_item_ik.jmlkotagih, 0)),0) INTO djmllama,djmlretur,djmlkotagih
	FROM tbl_item_ik
	INNER JOIN tbl_item_im ON (tbl_item_ik.iddetailim = tbl_item_im.iddetail)
	WHERE (tbl_item_ik.iddetailtrs = pidtrs) AND (tbl_item_im.tanggal < ptanggal); 
	---IK---

	--CEK ADA RETUR--
	SELECT tbl_item_ik.jmlretur INTO diretur 
	FROM tbl_item_ik WHERE tbl_item_ik.iddetailtrs = pidtrs;

	djmlretur2 = 0;
	IF (diretur) > 0 THEN
		RAISE '(IK)Maaf Stok Item : % tidak dapat diubah karena telah terjadi retur. ' , pkodeitem;
	ELSE
		--JIKA TIDAK ADA RETUR--
		--CEK RETUR DIBAWAHNYA--
		SELECT COALESCE(SUM(COALESCE(tbl_item_ikret.jumlahdasar, 0)),0) AS jmlretur INTO djmlretur2
                FROM tbl_item_ikret 
        	INNER JOIN tbl_ikhd ON(tbl_ikhd.notransaksi = tbl_item_ikret.notransaksi) 
        	WHERE (tbl_item_ikret.kodeitem = pkodeitem) AND (tbl_ikhd.tanggal > ptanggal) AND (tbl_ikhd.kantordari = pkantor);    
		
	END IF;

	--RAISE 'dsisastok % + djmllama % - djmldasar %, ptanggal %, djmlretur %, djmlretur2xx %', dsisastok + djmlretur2, djmllama, djmldasar, ptanggal, djmlretur, djmlretur2;
	--dsisastok=dsisastok + djmlretur2;

	IF (((dsisastok + djmllama) - djmldasar) - djmlretur2) < 0 THEN
		RAISE '(IK)Maaf Stok Item : % tidak cukup. Pastikan Stok Item cukup, Silahkan Cek Kartu Stok. ' , pkodeitem;
	END IF;

	IF (djmlretur) > 0 THEN
		RAISE '(IK)Maaf Stok Item : % tidak dapat diubah karena telah terjadi retur. ' , pkodeitem;
	END IF;

	IF (djmlkotagih) > 0 THEN
		RAISE '(IK)Maaf Stok Item : % tidak dapat diubah karena telah terjadi tagihan. ' , pkodeitem;
	END IF;

	FOR recData IN (

		SELECT iddetailim,kodeitem,jumlahdasar,iddetailtrs, origin_iddt, origin_tipe, ori_iddetail, ori_tipe FROM tbl_item_ik
		WHERE (iddetailtrs = pidtrs)

	) LOOP		

		IF (ptransfer) = 0 THEN
		
			UPDATE tbl_item_im SET 
			keluar = keluar - recData.jumlahdasar, 
			sisa = (masuk + rekeluar) - (((keluar+transfer) - recData.jumlahdasar) + remasuk)		
			WHERE iddetail = recData.iddetailim;
			
			-- update origin --
			UPDATE tbl_item_im SET 
			keluar_konsi = keluar_konsi - recData.jumlahdasar, 
			sisa_konsi = (masuk + rekeluar_konsi) - (((keluar_konsi) - recData.jumlahdasar) + remasuk)			
			WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;


		ELSEIF (ptransfer) = 1 THEN
		
			UPDATE tbl_item_im SET 
			transfer = transfer - recData.jumlahdasar,
			sisa = (masuk + rekeluar) - (((keluar+transfer) - recData.jumlahdasar) + remasuk)
			WHERE iddetail = recData.iddetailim;

		END IF;
	

	END LOOP;
		
	DELETE FROM tbl_item_ik WHERE iddetailtrs = pidtrs;

	-- 
	icntdt = 0;
	IF (shppsys = '1') THEN -- fifo --
		
		
		FOR recData IN (

			
			SELECT tbl_item_im.notransaksi,tbl_item_im.tanggal, tbl_item_im.hargadasar, 
				tbl_item_im.iddetail, tbl_item_im.satuandasar, tbl_item_im.sisa, tbl_item_im.sisa_konsi, tbl_item_im.tipe,
				tbl_item_im.origin_iddt, tbl_item_im.origin_tipe, tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe
			FROM tbl_item_im
			WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.kodekantor = pkantor) AND (tbl_item_im.sisa > 0) 
			ORDER BY tbl_item_im.tanggal

			
		) LOOP

			icntdt = icntdt + 1;
			siddtpk = pidtrs || '-' || icntdt;
			
			dsisa = recData.sisa; 
			
			EXIT WHEN done = 1;
			
			IF (dsisa >= djmldasar) THEN
			
				djmlupd = djmldasar;
				djmldasar = djmldasar - djmlupd;
				done = 1;
				
			ELSE

				djmlupd = dsisa;
				djmldasar = djmldasar - djmlupd;
				done = 0;
				
			END IF;
				
			INSERT INTO tbl_item_ik(IDDetailIM,NoTransaksi,KodeKantor,
			KodeItem,JumlahDasar,HargaDasar,Tipe, SatuanDasar,iddetailtrs,iddetail,tanggal, --jmlretur, jmlkotagih, 
			origin_tipe, origin_iddt, ori_iddetail, ori_tipe)
			VALUES(recData.iddetail,pnotrs,pkantor,pkodeitem,djmlupd,
			recData.hargadasar,ptipe,recData.satuandasar,pidtrs,siddtpk,ptanggal, --djmlretur, djmlkotagih,
			recData.origin_tipe, recData.origin_iddt, recData.ori_iddetail, recData.ori_tipe);			

			dtotalhpp = dtotalhpp + (recData.hargadasar * djmlupd);
						
			
			IF (ptransfer) = 0 THEN

	
				UPDATE tbl_item_im SET 
				keluar = keluar + djmlupd, 
				sisa = (masuk + rekeluar) - (keluar + transfer + remasuk + djmlupd)		
				WHERE iddetail = recData.iddetail;
			
	
				UPDATE tbl_item_im SET 
				keluar_konsi = keluar_konsi + djmlupd, 
				sisa_konsi = (masuk + rekeluar_konsi) - (keluar_konsi + remasuk + djmlupd)			
				WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;

			ELSEIF (ptransfer) = 1 THEN
			
		
				UPDATE tbl_item_im SET 
				transfer = transfer + djmlupd,		
				sisa = (masuk + rekeluar) - (keluar + transfer + remasuk + djmlupd)
				WHERE iddetail = recData.iddetail;
				

			END IF;


		END LOOP;

	ELSEIF (shppsys = '2') THEN -- lifo --
		

		FOR recData IN (			

			SELECT tbl_item_im.notransaksi,tbl_item_im.tanggal, tbl_item_im.hargadasar, 
				tbl_item_im.iddetail, tbl_item_im.satuandasar, tbl_item_im.sisa, tbl_item_im.tipe, 
				tbl_item_im.origin_iddt, tbl_item_im.origin_tipe, tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe
			FROM tbl_item_im
			WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.kodekantor = pkantor) AND (tbl_item_im.sisa > 0)
			ORDER BY tbl_item_im.tanggal  DESC

			
		) LOOP

			icntdt = icntdt + 1;
			siddtpk = pidtrs || '-' || icntdt;
			
			dsisa = recData.sisa;
			
			EXIT WHEN done = 1;
			
			IF (dsisa >= djmldasar) THEN
			
				djmlupd = djmldasar;
				djmldasar = djmldasar - djmlupd;
				done = 1;
				
			ELSE

				djmlupd = dsisa;
				djmldasar = djmldasar - djmlupd;
				done = 0;
				
			END IF;
				
			INSERT INTO tbl_item_ik(IDDetailIM,NoTransaksi,KodeKantor,
			KodeItem,JumlahDasar,HargaDasar,Tipe, SatuanDasar,iddetailtrs,iddetail, --jmlretur, jmlkotagih, 
			tanggal,origin_tipe, origin_iddt, ori_iddetail, ori_tipe)
			VALUES(recData.iddetail,pnotrs,pkantor,pkodeitem,djmlupd,
			recData.hargadasar,ptipe,recData.satuandasar,pidtrs,siddtpk,ptanggal, --djmlretur, djmlkotagih, 
			recData.origin_tipe, recData.origin_iddt, recData.ori_iddetail, recData.ori_tipe);			

			dtotalhpp = dtotalhpp + (recData.hargadasar * djmlupd);
			


			IF (ptransfer) = 0 THEN
		
				UPDATE tbl_item_im SET 
				keluar = keluar + djmlupd, 
				sisa = (masuk + rekeluar) - (keluar + transfer + remasuk + djmlupd)		
				WHERE iddetail = recData.iddetail;

				UPDATE tbl_item_im SET 
				keluar_konsi = keluar_konsi + djmlupd, 
				sisa_konsi = (masuk + rekeluar_konsi) - (keluar_konsi + remasuk + djmlupd)			
				WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;

			ELSEIF (ptransfer) = 1 THEN
			
				UPDATE tbl_item_im SET 
				transfer = transfer + djmlupd,		
				sisa = (masuk + rekeluar) - (keluar + transfer + remasuk + djmlupd)
				WHERE iddetail = recData.iddetail;
				
			END IF;


		END LOOP;

	ELSEIF (shppsys = '3') THEN -- avg --
		
		-- get avg harga --
		SELECT div_value(SUM(tbl_item_im.hargadasar * tbl_item_im.sisa),  SUM(tbl_item_im.sisa),3) INTO davghd
		FROM tbl_imhd
		INNER JOIN tbl_imdt ON (tbl_imhd.notransaksi = tbl_imdt.notransaksi)
		INNER JOIN tbl_item_im ON (tbl_imdt.iddetail = tbl_item_im.iddetailtrs)
		WHERE (tbl_imdt.kodeitem = pkodeitem) AND (tbl_imhd.kodekantor = pkantor)
		HAVING SUM(tbl_item_im.sisa) > 0;		
	
		FOR recData IN (

			
			SELECT tbl_item_im.notransaksi,tbl_item_im.tanggal, tbl_item_im.hargadasar, 
				tbl_item_im.iddetail, tbl_item_im.satuandasar, tbl_item_im.sisa, tbl_item_im.tipe,
				tbl_item_im.origin_iddt, tbl_item_im.origin_tipe, tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe
			FROM tbl_item_im
			WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.kodekantor = pkantor) AND (tbl_item_im.sisa > 0)
			ORDER BY tbl_item_im.tanggal ASC
			

			
		) LOOP

			icntdt = icntdt + 1;
			siddtpk = pidtrs || '-' || icntdt;
			
			dsisa = recData.sisa;
			
			EXIT WHEN done = 1;
			
			IF (dsisa >= djmldasar) THEN
			
				djmlupd = djmldasar;
				djmldasar = djmldasar - djmlupd;
				done = 1;
				
			ELSE

				djmlupd = dsisa;
				djmldasar = djmldasar - djmlupd;
				done = 0;
				
			END IF;
				
			INSERT INTO tbl_item_ik(IDDetailIM,NoTransaksi,KodeKantor,
			KodeItem,JumlahDasar,HargaDasar,Tipe, SatuanDasar,iddetailtrs,iddetail,tanggal, --jmlretur, jmlkotagih,  
			origin_tipe, origin_iddt, ori_iddetail, ori_tipe)
			VALUES(recData.iddetail,pnotrs,pkantor,pkodeitem,djmlupd,
			davghd,ptipe,recData.satuandasar,pidtrs,siddtpk,ptanggal, --djmlretur, djmlkotagih, 
			recData.origin_tipe, recData.origin_iddt, recData.ori_iddetail, recData.ori_tipe);			

			dtotalhpp = dtotalhpp + (recData.hargadasar * djmlupd);
			


			IF (ptransfer) = 0 THEN
		
				UPDATE tbl_item_im SET 
				keluar = keluar + djmlupd, 
				sisa = (masuk + rekeluar) - (keluar + transfer + remasuk + djmlupd)		
				WHERE iddetail = recData.iddetail;

				UPDATE tbl_item_im SET 
				keluar_konsi = keluar_konsi + djmlupd, 
				sisa_konsi = (masuk + rekeluar_konsi) - (keluar_konsi + remasuk + djmlupd)			
				WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;

			ELSEIF (ptransfer) = 1 THEN
			
				UPDATE tbl_item_im SET 
				transfer = transfer + djmlupd,		
				sisa = (masuk + rekeluar) - (keluar + transfer + remasuk + djmlupd)
				WHERE iddetail = recData.iddetail;
				
			END IF;


		END LOOP;

	END IF;
	
	RETURN dtotalhpp;
	
END;
$$;


ALTER FUNCTION public.hpp_ik(pidtrs character varying, pnotrs character varying, ptanggal timestamp without time zone, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer, ptransfer integer) OWNER TO sysi5adm;

--
-- Name: hpp_ik_del(character varying, character varying, character varying, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_del(pidtrs character varying, pnotrs character varying, pkodeitem character varying, ptransfer integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  

  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
  djmllama  NUMERIC;
  djmlretur NUMERIC;
  djmlkotagih NUMERIC;
  
BEGIN

	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
	-- by ugi. 20.02.17 
	-- isi cek jmltagih
	-- by ugi 15.6.17
	-- pemisahan trs biasa dan konsi, perbaikan transfer

	SELECT COALESCE(SUM(COALESCE(tbl_item_ik.jmlretur, 0)),0),
	COALESCE(SUM(COALESCE(tbl_item_ik.jmlkotagih, 0)),0) 
	INTO djmlretur, djmlkotagih
	FROM tbl_item_ik
	WHERE (tbl_item_ik.iddetailtrs = pidtrs);

	IF (djmlretur) > 0 THEN
		RAISE 'Maaf Stok Item : % tidak dapat diubah karena telah terjadi retur. ' , pkodeitem;
	END IF;

	
	IF (djmlkotagih) > 0 THEN
		RAISE 'Maaf Stok Item : % tidak dapat diubah karena telah terjadi tagihan. ' , pkodeitem;
	END IF;
	

	FOR recData IN (

		SELECT iddetailim,kodeitem,jumlahdasar,iddetailtrs, origin_iddt, origin_tipe, ori_iddetail, ori_tipe  FROM tbl_item_ik
		WHERE (iddetailtrs = pidtrs)

	) LOOP		




		IF (ptransfer = 0) THEN
			
			
			UPDATE tbl_item_im SET 
			keluar = keluar - recData.jumlahdasar, 
			sisa = (masuk + rekeluar) - (((keluar+transfer) - recData.jumlahdasar) + remasuk)
			WHERE iddetail = recData.iddetailim;
			
			-- update origin --
			UPDATE tbl_item_im SET 
			keluar_konsi = keluar_konsi - recData.jumlahdasar, 
			sisa_konsi = (masuk + rekeluar_konsi) - (((keluar_konsi) - recData.jumlahdasar) + remasuk) 	
			WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;

		ELSEIF (ptransfer = 1) THEN

			UPDATE tbl_item_im SET 
			transfer = transfer - recData.jumlahdasar,	
			sisa = (masuk + rekeluar) - (((keluar+transfer) - recData.jumlahdasar) + remasuk)
			WHERE iddetail = recData.iddetailim;

		END IF;

	END LOOP;


		
	DELETE FROM tbl_item_ik WHERE iddetailtrs = pidtrs;

	-- 

	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_ik_del(pidtrs character varying, pnotrs character varying, pkodeitem character varying, ptransfer integer) OWNER TO sysi5adm;

--
-- Name: hpp_ik_kotag(character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_kotag(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  shppsys   VARCHAR;
  icntdt    INTEGER;
  siddtpk   VARCHAR;
  davghd    NUMERIC;
  
  done 	    INT DEFAULT 0;
  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
  djmllama  NUMERIC;
  djmlsisa  NUMERIC;
  
  djmljual  	NUMERIC;
  djmlsdhtagih	NUMERIC;
  ssatuanjual	VARCHAR;
  
BEGIN

	--RAISE 'kode % ' , pidtrsjual;
	-- membuat tagihan konsi-out - untuk mendapatkan hppnya saja --
	-- 2017-06
	
	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	sstdasar  = getitemsatuandasar(pkodeitem);

	SELECT tbl_item.hppsys INTO shppsys
	FROM tbl_item
	WHERE tbl_item.kodeitem = pkodeitem;

	-- cek stok dulu --

	SELECT SUM(tbl_item_ik.jumlahdasar - tbl_item_ik.jmlretur - tbl_item_ik.jmlkotagih) INTO dsisastok
	FROM tbl_item_ik
	WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailtrs = pidtrsjual);
	
	SELECT SUM(tbl_item_ikko.jumlahdasar) INTO djmllama
	FROM tbl_item_ikko
	WHERE tbl_item_ikko.kodeitem = pkodeitem AND tbl_item_ikko.iddetailtrs = pidtrs;

	
	SELECT jmlkonsibayar, jumlah, satuan INTO djmlsdhtagih, djmljual, ssatuanjual
	FROM tbl_ikdt
	WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual);


	djmllama = COALESCE(djmllama, 0);
	djmljual = djmljual * getjumlahsatuan(pkodeitem, ssatuanjual);

	--RAISE 'jual = %, retur = %, baru = %, lama = %',djmljual, djmlsdhtagih, djmldasar, djmllama;

	IF (((djmljual - djmlsdhtagih) + djmllama) - djmldasar) < 0 THEN
	    RAISE 'RT01=Maaf Item : % tidak cukup untuk di tagih.' , pkodeitem;       
	END IF;
    
	IF ((dsisastok + djmllama) - djmldasar) < 0 THEN
		RAISE 'MST01=Maaf Item : % tidak cukup untuk di tagih. ' , pkodeitem;
	END IF;

	
	FOR recData IN (

		SELECT iddetailik,kodeitem,jumlahdasar,iddetailtrs FROM tbl_item_ikko
		WHERE (iddetailtrs = pidtrs)

	) LOOP		
		
		UPDATE tbl_item_ik SET 
		jmlkotagih = jmlkotagih - recData.jumlahdasar			
		WHERE iddetail = recData.iddetailik;


		UPDATE tbl_ikdt SET 
		jmlkonsibayar = jmlkonsibayar - recData.jumlahdasar
		WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual);
		
		

	END LOOP;
	
		
	DELETE FROM tbl_item_ikko WHERE iddetailtrs = pidtrs;

	-- 
	icntdt = 0;
		
		
	FOR recData IN (

		SELECT tbl_item_ik.iddetail, tbl_item_ik.notransaksi, tbl_item_ik.tanggal,
		tbl_item_ik.kodeitem, tbl_item_ik.jumlahdasar, tbl_item_ik.satuandasar,
		tbl_item_ik.hargadasar, tbl_item_ik.jmlkotagih, (tbl_item_ik.jumlahdasar - tbl_item_ik.jmlkotagih) as sisa
		FROM tbl_item_ik
		WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailtrs = pidtrsjual) AND ((tbl_item_ik.jumlahdasar - tbl_item_ik.jmlkotagih) > 0)
		ORDER BY tbl_item_ik.tanggal,tbl_item_ik.iddetail
		
		
	) LOOP

		icntdt = icntdt + 1;
		siddtpk = pidtrs || '-' || icntdt;
		
		dsisa = recData.sisa;
		
		EXIT WHEN done = 1;
		
		IF (dsisa >= djmldasar) THEN
		
			djmlupd = djmldasar;
			djmldasar = djmldasar - djmlupd;
			done = 1;
			
		ELSE

			djmlupd = dsisa;
			djmldasar = djmldasar - djmlupd;
			done = 0;
			
		END IF;
			
		INSERT INTO tbl_item_ikko(iddetail, iddetailik, iddetailtrs, 
		notransaksi, kodeitem, jumlahdasar, hargadasar)
		VALUES(siddtpk, recData.iddetail, pidtrs, pnotrs, pkodeitem,djmlupd,
		recData.hargadasar);			

		UPDATE tbl_item_ik SET 
		jmlkotagih = jmlkotagih + djmlupd		
		WHERE iddetail = recData.iddetail;

		UPDATE tbl_ikdt SET 
		jmlkonsibayar = jmlkonsibayar + djmlupd	
		WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual);
		
		
	END LOOP;

	
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_ik_kotag(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: hpp_ik_kotag_del(character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_kotag_del(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkodeitem character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  shppsys   VARCHAR;
  icntdt    INTEGER;
  siddtpk   VARCHAR;
  davghd    NUMERIC;
  
  done 	    INT DEFAULT 0;
  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
  djmllama  NUMERIC;
  djmlsisa  NUMERIC;
  
BEGIN
	
	
	FOR recData IN (

		SELECT iddetailik,kodeitem,jumlahdasar,iddetailtrs FROM tbl_item_ikko
		WHERE (iddetailtrs = pidtrs)

	) LOOP		
		
		UPDATE tbl_item_ik SET 
		jmlkotagih = jmlkotagih - recData.jumlahdasar			
		WHERE iddetail = recData.iddetailik;


		UPDATE tbl_ikdt SET 
		jmlkonsibayar = jmlkonsibayar - recData.jumlahdasar
		WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual);
		
		
	END LOOP;
	
		
	DELETE FROM tbl_item_ikko WHERE iddetailtrs = pidtrs;

	-- 
		
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_ik_kotag_del(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkodeitem character varying) OWNER TO sysi5adm;

--
-- Name: hpp_ik_kotag_serial(character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, character varying, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_kotag_serial(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pnoserial character varying, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  shppsys   VARCHAR;
  icntdt    INTEGER;
  siddtpk   VARCHAR;
  davghd    NUMERIC;
  done 	    INT DEFAULT 0;
  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
  djmllama  NUMERIC;
  djmlsisa  NUMERIC;
  djmljual  	NUMERIC;
  djmlsdhtagih	NUMERIC;
  ssatuanjual	VARCHAR;
  siddetailtrsik VARCHAR;

  

BEGIN

	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	sstdasar  = getitemsatuandasar(pkodeitem);

	SELECT tbl_item.hppsys INTO shppsys
	FROM tbl_item
	WHERE tbl_item.kodeitem = pkodeitem;


	-- cek stok dulu --

	SELECT SUM(tbl_item_ik.jumlahdasar - tbl_item_ik.jmlretur - tbl_item_ik.jmlkotagih) INTO dsisastok
	FROM tbl_item_ik
	WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailserial = pnoserial|| '-' ||pidtrsjual  );

	SELECT SUM(tbl_item_ikko.jumlahdasar) INTO djmllama
	FROM tbl_item_ikko
	WHERE tbl_item_ikko.kodeitem = pkodeitem AND tbl_item_ikko.iddetailserial = pnoserial|| '-' ||pidtrs ;

	SELECT jmlkonsibayar, jumlah, satuan INTO djmlsdhtagih, djmljual, ssatuanjual
	FROM tbl_ikdt
	WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual );

	djmllama = COALESCE(djmllama, 0);
	djmljual = djmljual * getjumlahsatuan(pkodeitem, ssatuanjual);

	--RAISE 'jual = %, retur = %, baru = %, lama = %',djmljual, djmlsdhtagih, djmldasar, djmllama;

	IF (((djmljual - djmlsdhtagih) + djmllama) - djmldasar) < 0 THEN

	    RAISE 'RT01=Maaf Item : % tidak cukup untuk di tagih.' , pkodeitem;       

	END IF;

	IF ((dsisastok + djmllama) - djmldasar) < 0 THEN

		RAISE 'MST01=Maaf Item : % tidak cukup untuk di tagih. ' , pkodeitem;

	END IF;

	FOR recData IN (

		SELECT iddetailik,kodeitem,jumlahdasar,iddetailtrs FROM tbl_item_ikko
		WHERE (iddetailserial = pnoserial|| '-' ||pidtrs)

	) LOOP		

		UPDATE tbl_item_ik SET 
		jmlkotagih = jmlkotagih - recData.jumlahdasar			
		WHERE iddetail = recData.iddetailik;

		UPDATE tbl_ikdt SET 
		jmlkonsibayar = jmlkonsibayar - recData.jumlahdasar
		WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual );

	END LOOP;

	DELETE FROM tbl_item_ikko WHERE iddetailserial = pnoserial|| '-' ||pidtrs;

	icntdt = 0;

	FOR recData IN (

		SELECT tbl_item_ik.iddetail, tbl_item_ik.iddetailtrs, tbl_item_ik.notransaksi, tbl_item_ik.tanggal,
		tbl_item_ik.kodeitem, tbl_item_ik.jumlahdasar, tbl_item_ik.satuandasar,
		tbl_item_ik.hargadasar, tbl_item_ik.jmlkotagih, (tbl_item_ik.jumlahdasar - tbl_item_ik.jmlkotagih) as sisa
		FROM tbl_item_ik
		WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailserial = pnoserial|| '-' ||pidtrsjual) AND ((tbl_item_ik.jumlahdasar - tbl_item_ik.jmlkotagih) > 0)
		ORDER BY tbl_item_ik.tanggal,tbl_item_ik.iddetail

	) LOOP

		icntdt = icntdt + 1;
		siddtpk = pnoserial|| '-' ||pidtrs || '-' || icntdt;

		dsisa = recData.sisa;

		EXIT WHEN done = 1;

		IF (dsisa >= djmldasar) THEN

			djmlupd = djmldasar;
			djmldasar = djmldasar - djmlupd;
			done = 1;

		ELSE

			djmlupd = dsisa;
			djmldasar = djmldasar - djmlupd;
			done = 0;

		END IF;

		INSERT INTO tbl_item_ikko(iddetail, iddetailik, iddetailtrs, iddetailserial, 
		notransaksi, kodeitem, jumlahdasar, hargadasar)
		VALUES(siddtpk, recData.iddetail, pidtrs, pnoserial|| '-' || pidtrs,  pnotrs, pkodeitem,djmlupd,
		recData.hargadasar);			

		UPDATE tbl_item_ik SET 
		jmlkotagih = jmlkotagih + djmlupd		
		WHERE iddetail = recData.iddetail;

		UPDATE tbl_ikdt SET 
		jmlkonsibayar = jmlkonsibayar + djmlupd	
		WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual);		

	END LOOP;

	RETURN 0;

END;

$$;


ALTER FUNCTION public.hpp_ik_kotag_serial(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pnoserial character varying, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: hpp_ik_kotag_serial_v3(character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, character varying, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_kotag_serial_v3(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pnoserial character varying, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  shppsys   VARCHAR;
  icntdt    INTEGER;
  siddtpk   VARCHAR;
  davghd    NUMERIC;
  done 	    INT DEFAULT 0;
  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
  djmllama  NUMERIC;
  djmlsisa  NUMERIC;
  djmljual  	NUMERIC;
  djmlkonversi	NUMERIC;
  djmlsdhtagih	NUMERIC;
  ssatuanjual	VARCHAR;
  siddetailtrsik VARCHAR;

  

BEGIN

	--dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	--djmldasar = dkonversi * pjumlah;
	--sstdasar  = getitemsatuandasar(pkodeitem);

	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --

	SELECT tbl_item.hppsys INTO shppsys
	FROM tbl_item
	WHERE tbl_item.kodeitem = pkodeitem;


	-- cek stok dulu --

	SELECT SUM(tbl_item_ik.jumlahdasar - tbl_item_ik.jmlretur - tbl_item_ik.jmlkotagih) INTO dsisastok
	FROM tbl_item_ik
	WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailserial = pnoserial|| '-' ||pidtrsjual  );

	SELECT SUM(tbl_item_ikko.jumlahdasar) INTO djmllama
	FROM tbl_item_ikko
	WHERE tbl_item_ikko.kodeitem = pkodeitem AND tbl_item_ikko.iddetailserial = pnoserial|| '-' ||pidtrs ;

	SELECT jmlkonsibayar, jumlah, satuan, jmlkonversi INTO djmlsdhtagih, djmljual, ssatuanjual, djmlkonversi
	FROM tbl_ikdt
	WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual );

	djmllama = COALESCE(djmllama, 0);
	djmljual = djmljual *  djmlkonversi; --getjumlahsatuan(pkodeitem, ssatuanjual);
	djmljual = ROUND(djmljual, 3); -- FIX 28.08.19

	--RAISE 'jual = %, retur = %, baru = %, lama = %',djmljual, djmlsdhtagih, djmldasar, djmllama;

	IF (((djmljual - djmlsdhtagih) + djmllama)) < 0 THEN

	    RAISE 'RT01=Maaf Item : % tidak cukup untuk di tagih.' , pkodeitem;       

	END IF;

	--IF ((dsisastok + djmllama) - djmldasar) < 0 THEN

	--	RAISE 'MST01=Maaf Item : % tidak cukup untuk di tagih. ' , pkodeitem;

	--END IF;

	FOR recData IN (

		SELECT iddetailik,kodeitem,jumlahdasar,iddetailtrs FROM tbl_item_ikko
		WHERE (iddetailserial = pnoserial|| '-' ||pidtrs)

	) LOOP		

		UPDATE tbl_item_ik SET 
		jmlkotagih = jmlkotagih - recData.jumlahdasar			
		WHERE iddetail = recData.iddetailik;

		UPDATE tbl_ikdt SET 
		jmlkonsibayar = jmlkonsibayar - recData.jumlahdasar
		WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual );

	END LOOP;

	DELETE FROM tbl_item_ikko WHERE iddetailserial = pnoserial|| '-' ||pidtrs;

	icntdt = 0;

	FOR recData IN (

		SELECT tbl_item_ik.iddetail, tbl_item_ik.iddetailtrs, tbl_item_ik.notransaksi, tbl_item_ik.tanggal,
		tbl_item_ik.kodeitem, tbl_item_ik.jumlahdasar, tbl_item_ik.satuandasar,
		tbl_item_ik.hargadasar, tbl_item_ik.jmlkotagih, (tbl_item_ik.jumlahdasar - tbl_item_ik.jmlkotagih) as sisa
		FROM tbl_item_ik
		WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailserial = pnoserial|| '-' ||pidtrsjual) AND ((tbl_item_ik.jumlahdasar - tbl_item_ik.jmlkotagih) > 0)
		ORDER BY tbl_item_ik.tanggal,tbl_item_ik.iddetail

	) LOOP

		icntdt = icntdt + 1;
		siddtpk = pnoserial|| '-' ||pidtrs || '-' || icntdt;

		dsisa = recData.sisa;

		EXIT WHEN done = 1;

		IF (dsisa >= djmljual) THEN

			djmlupd = djmljual;
			--djmldasar = djmldasar - djmlupd;
			done = 1;

		ELSE

			djmlupd = dsisa;
			--djmldasar = djmldasar - djmlupd;
			done = 0;

		END IF;

		INSERT INTO tbl_item_ikko(iddetail, iddetailik, iddetailtrs, iddetailserial, 
		notransaksi, kodeitem, jumlahdasar, hargadasar)
		VALUES(siddtpk, recData.iddetail, pidtrs, pnoserial|| '-' || pidtrs,  pnotrs, pkodeitem,djmlupd,
		recData.hargadasar);			

		UPDATE tbl_item_ik SET 
		jmlkotagih = jmlkotagih + djmlupd		
		WHERE iddetail = recData.iddetail;

		UPDATE tbl_ikdt SET 
		jmlkonsibayar = jmlkonsibayar + djmlupd	
		WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual);		

	END LOOP;

	RETURN 0;

END;

$$;


ALTER FUNCTION public.hpp_ik_kotag_serial_v3(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pnoserial character varying, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: hpp_ik_kotag_serialdel(character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_kotag_serialdel(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkodeitem character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  shppsys   VARCHAR;
  icntdt    INTEGER;
  siddtpk   VARCHAR;
  davghd    NUMERIC;
  done 	    INT DEFAULT 0;
  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
  djmllama  NUMERIC;
  djmlsisa  NUMERIC;

  

BEGIN

	FOR recData IN (

		SELECT tbl_item_ikko.iddetailik, tbl_item_ikko.kodeitem, tbl_item_ikko.jumlahdasar, tbl_item_ikko.iddetailtrs
		FROM tbl_item_ikko
		WHERE (tbl_item_ikko.iddetailserial = pidtrs)

	) LOOP		

		UPDATE tbl_item_ik SET 
		jmlkotagih = jmlkotagih - recData.jumlahdasar			
		WHERE iddetail = recData.iddetailik;

		UPDATE tbl_ikdt SET 
		jmlkonsibayar = jmlkonsibayar - recData.jumlahdasar
		WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual );

	END LOOP;

	DELETE FROM tbl_item_ikko WHERE iddetailserial = pidtrs;

	RETURN 0;

END;

$$;


ALTER FUNCTION public.hpp_ik_kotag_serialdel(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkodeitem character varying) OWNER TO sysi5adm;

--
-- Name: hpp_ik_kotag_v3(character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, integer, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_kotag_v3(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer, pkonversi numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  shppsys   VARCHAR;
  icntdt    INTEGER;
  siddtpk   VARCHAR;
  davghd    NUMERIC;
  
  done 	    INT DEFAULT 0;
  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
  djmllama  NUMERIC;
  djmlsisa  NUMERIC;
  
  djmljual  	NUMERIC;
  djmlsdhtagih	NUMERIC;
  ssatuanjual	VARCHAR;
  
BEGIN

	--RAISE 'kode % ' , pidtrsjual;
	-- membuat tagihan konsi-out - untuk mendapatkan hppnya saja --
	-- 2017-06
	
	--dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = pkonversi * pjumlah; --pke konversi dari jmlkonversi
	djmldasar = ROUND(djmldasar, 3); -- FIX 28.08.19
	
	sstdasar  = getitemsatuandasar(pkodeitem);

	SELECT tbl_item.hppsys INTO shppsys
	FROM tbl_item
	WHERE tbl_item.kodeitem = pkodeitem;

	-- cek stok dulu --

	SELECT SUM(tbl_item_ik.jumlahdasar - tbl_item_ik.jmlretur - tbl_item_ik.jmlkotagih) INTO dsisastok
	FROM tbl_item_ik
	WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailtrs = pidtrsjual);
	
	SELECT SUM(tbl_item_ikko.jumlahdasar) INTO djmllama
	FROM tbl_item_ikko
	WHERE tbl_item_ikko.kodeitem = pkodeitem AND tbl_item_ikko.iddetailtrs = pidtrs;

	
	SELECT jmlkonsibayar, jumlah, satuan INTO djmlsdhtagih, djmljual, ssatuanjual
	FROM tbl_ikdt
	WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual);


	djmllama = COALESCE(djmllama, 0);
	--djmljual = djmljual * getjumlahsatuan(pkodeitem, ssatuanjual);
	djmljual = djmljual * pkonversi;
	djmljual = ROUND(djmljual, 3); -- FIX 28.08.19
	
	--RAISE 'jual = %, retur = %, baru = %, lama = %',djmljual, djmlsdhtagih, djmldasar, djmllama;

	IF (((djmljual - djmlsdhtagih) + djmllama) - djmldasar) < 0 THEN
	    RAISE 'RT01=Maaf Item : % tidak cukup untuk di tagih.' , pkodeitem;       
	END IF;
    
	IF ((dsisastok + djmllama) - djmldasar) < 0 THEN
		RAISE 'MST01=Maaf Item : % tidak cukup untuk di tagih. ' , pkodeitem;
	END IF;

	
	FOR recData IN (

		SELECT iddetailik,kodeitem,jumlahdasar,iddetailtrs FROM tbl_item_ikko
		WHERE (iddetailtrs = pidtrs)

	) LOOP		
		
		UPDATE tbl_item_ik SET 
		jmlkotagih = jmlkotagih - recData.jumlahdasar			
		WHERE iddetail = recData.iddetailik;


		UPDATE tbl_ikdt SET 
		jmlkonsibayar = jmlkonsibayar - recData.jumlahdasar
		WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual);
		
		

	END LOOP;
	
		
	DELETE FROM tbl_item_ikko WHERE iddetailtrs = pidtrs;

	-- 
	icntdt = 0;
		
		
	FOR recData IN (

		SELECT tbl_item_ik.iddetail, tbl_item_ik.notransaksi, tbl_item_ik.tanggal,
		tbl_item_ik.kodeitem, tbl_item_ik.jumlahdasar, tbl_item_ik.satuandasar,
		tbl_item_ik.hargadasar, tbl_item_ik.jmlkotagih, (tbl_item_ik.jumlahdasar - tbl_item_ik.jmlkotagih) as sisa
		FROM tbl_item_ik
		WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailtrs = pidtrsjual) AND ((tbl_item_ik.jumlahdasar - tbl_item_ik.jmlkotagih) > 0)
		ORDER BY tbl_item_ik.tanggal,tbl_item_ik.iddetail
		
		
	) LOOP

		icntdt = icntdt + 1;
		siddtpk = pidtrs || '-' || icntdt;
		
		dsisa = recData.sisa;
		
		EXIT WHEN done = 1;
		
		IF (dsisa >= djmldasar) THEN
		
			djmlupd = djmldasar;
			djmldasar = djmldasar - djmlupd;
			done = 1;
			
		ELSE

			djmlupd = dsisa;
			djmldasar = djmldasar - djmlupd;
			done = 0;
			
		END IF;
			
		INSERT INTO tbl_item_ikko(iddetail, iddetailik, iddetailtrs, 
		notransaksi, kodeitem, jumlahdasar, hargadasar)
		VALUES(siddtpk, recData.iddetail, pidtrs, pnotrs, pkodeitem,djmlupd,
		recData.hargadasar);			

		UPDATE tbl_item_ik SET 
		jmlkotagih = jmlkotagih + djmlupd		
		WHERE iddetail = recData.iddetail;

		UPDATE tbl_ikdt SET 
		jmlkonsibayar = jmlkonsibayar + djmlupd	
		WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual);
		
		
	END LOOP;

	
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_ik_kotag_v3(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer, pkonversi numeric) OWNER TO sysi5adm;

--
-- Name: hpp_ik_retur(character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_retur(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  shppsys   VARCHAR;
  icntdt    INTEGER;
  siddtpk   VARCHAR;
  davghd    NUMERIC;
  done 	    INT DEFAULT 0;
  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
  djmllama  NUMERIC;
  djmlsisa  NUMERIC;

  ----
  djmltagihdsr NUMERIC;
  
  djmljual  	NUMERIC;
  djmlsdhretur	NUMERIC;
  ssatuanjual	VARCHAR;

BEGIN
	
	-- 12.7.16 ck. Perbaikan bug jika retur bukan dari gudang jualnya.
	-- cek dulu apakah barang terjual sesuai dengan gudang/tidak
	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
	-- by ugi 15.6.17
	-- pemisahan trs biasa dan konsi, perbaikan transfer

	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	sstdasar  = getitemsatuandasar(pkodeitem);

	SELECT tbl_item.hppsys INTO shppsys
	FROM tbl_item
	WHERE tbl_item.kodeitem = pkodeitem;

	-- cek stok dulu --

	SELECT COALESCE(SUM(tbl_item_ik.jumlahdasar - tbl_item_ik.jmlretur),0) INTO dsisastok
	FROM tbl_item_ik
	WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailtrs = pidtrsjual)
	AND tbl_item_ik.kodekantor = pkantor;

	SELECT COALESCE(SUM(tbl_item_ikret.jumlahdasar),0) INTO djmllama
	FROM tbl_item_ikret
	INNER JOIN tbl_item_ik ON (tbl_item_ik.iddetail = tbl_item_ikret.iddetailik)
	WHERE tbl_item_ikret.kodeitem = pkodeitem AND tbl_item_ikret.iddetailtrs = pidtrs
	AND tbl_item_ik.kodekantor = pkantor;

	SELECT COALESCE(SUM(tbl_item_im.sisa),0) INTO djmlsisa
	FROM tbl_item_im
	INNER JOIN tbl_item_ik ON (tbl_item_im.iddetail = tbl_item_ik.iddetailim)
	WHERE tbl_item_im.kodeitem = pkodeitem AND 
	tbl_item_ik.iddetailtrs = pidtrsjual AND tbl_item_ik.kodekantor = pkantor;

	SELECT jmlretur, jumlah, satuan INTO djmlsdhretur, djmljual, ssatuanjual
	FROM tbl_ikdt
	INNER JOIN tbl_ikhd ON (tbl_ikhd.notransaksi = tbl_ikdt.notransaksi)
	WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual) ;
	--AND tbl_ikhd.kantordari = pkantor;

	SELECT COALESCE(SUM(tbl_item_ik.jmlkotagih),0) INTO djmltagihdsr 
	FROM tbl_item_ik
	WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailtrs = pidtrsjual)
	AND tbl_item_ik.kodekantor = pkantor;

	
	djmllama = COALESCE(djmllama, 0);
	djmljual = djmljual * getjumlahsatuan(pkodeitem, ssatuanjual);
	
	--RAISE '%, %, %, %', djmljual, djmlsdhretur, djmllama, djmldasar;
	
	--IF (((djmljual - djmlsdhretur) + djmllama) - djmldasar) < 0 THEN

	--    RAISE 'RT01=Maaf Item : % tidak cukup untuk di retur.' , pkodeitem;       

	--END IF;
  
	
	IF ((dsisastok + djmllama) - djmldasar) < 0 THEN

		RAISE 'MST01=Maaf Item : % tidak cukup untuk di retur. ' , pkodeitem;

	END IF;

	IF (djmlsisa - djmllama) < 0 THEN

		RAISE 'Maaf Item : % tidak dapat diubah/dihapus karena barang yang diretur telah dikembalikan atau dijual kembali' , pkodeitem;

	END IF; 

	--RAISE 'dsisastok %, djmllama %, djmldasar %, djmltagihdasar = %', dsisastok, djmllama, djmldasar, djmltagihdsr;

	IF ((dsisastok + djmllama) - djmldasar) < djmltagihdsr THEN
		RAISE 'Maaf Item : % tidak dapat di retur karena telah terjadi tagihan atau tidak cukup untuk di retur' , pkodeitem;

	END IF;
	
	FOR recData IN (

		SELECT iddetailik,kodeitem,jumlahdasar,iddetailtrs, origin_iddt, origin_tipe, ori_iddetail, ori_tipe FROM tbl_item_ikret
		WHERE (iddetailtrs = pidtrs)

	) LOOP		

		UPDATE tbl_item_ik SET 
		jmlretur = jmlretur - recData.jumlahdasar			
		WHERE iddetail = recData.iddetailik;


		UPDATE tbl_item_im SET 
		rekeluar = rekeluar - recData.jumlahdasar,
		sisa = ((masuk - (keluar+transfer)) + (rekeluar - recData.jumlahdasar)) - remasuk
		WHERE iddetail IN (SELECT iddetailim FROM tbl_item_ik WHERE iddetail = recData.iddetailik);

		--update iddt asal--
		UPDATE tbl_item_im SET 
		rekeluar_konsi = rekeluar_konsi - recData.jumlahdasar,
		sisa_konsi = ((masuk - keluar_konsi) + (rekeluar_konsi - recData.jumlahdasar)) - remasuk
		WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
		
		

	END LOOP;		

	DELETE FROM tbl_item_ikret WHERE iddetailtrs = pidtrs;

	icntdt = 0;

	FOR recData IN (

		SELECT tbl_item_ik.iddetail, tbl_item_ik.notransaksi, tbl_item_ik.tanggal,
		tbl_item_ik.kodeitem, tbl_item_ik.jumlahdasar, tbl_item_ik.satuandasar,
		tbl_item_ik.hargadasar, tbl_item_ik.jmlretur, (tbl_item_ik.jumlahdasar - tbl_item_ik.jmlretur) as sisa,
		tbl_item_ik.origin_iddt, tbl_item_ik.origin_tipe, tbl_item_ik.ori_iddetail, tbl_item_ik.ori_tipe
		FROM tbl_item_ik
		WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailtrs = pidtrsjual) AND ((tbl_item_ik.jumlahdasar - tbl_item_ik.jmlretur) > 0)

		ORDER BY tbl_item_ik.tanggal,tbl_item_ik.iddetail		

	) LOOP
	
		icntdt = icntdt + 1;
		siddtpk = pidtrs || '-' || icntdt;
		dsisa = recData.sisa;
		EXIT WHEN done = 1;
	
		IF (dsisa >= djmldasar) THEN

			djmlupd = djmldasar;
			djmldasar = djmldasar - djmlupd;
			done = 1;
		
		ELSE
			djmlupd = dsisa;
			djmldasar = djmldasar - djmlupd;
			done = 0;

		END IF;

		INSERT INTO tbl_item_ikret(iddetail, iddetailik, iddetailtrs, 
		notransaksi, kodeitem, jumlahdasar, hargadasar, ori_iddetail, ori_tipe)
		VALUES(siddtpk, recData.iddetail, pidtrs, pnotrs, pkodeitem,djmlupd,
		recData.hargadasar, recData.ori_iddetail, recData.ori_tipe);			

		UPDATE tbl_item_ik SET 
		jmlretur = jmlretur + djmlupd		
		WHERE iddetail = recData.iddetail;

		UPDATE tbl_item_im SET 
		rekeluar = rekeluar + djmlupd,
		sisa = ((masuk - (keluar+transfer)) + (rekeluar + djmlupd)) - remasuk
		WHERE iddetail IN (SELECT iddetailim FROM tbl_item_ik WHERE iddetail = recData.iddetail);

		--update iddt asal--
		UPDATE tbl_item_im SET 
		rekeluar_konsi = rekeluar_konsi + djmlupd,
		sisa_konsi = ((masuk - keluar_konsi) + (rekeluar_konsi + djmlupd)) - remasuk
		WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
		


	END LOOP;

	RETURN 0;

	

END;

$$;


ALTER FUNCTION public.hpp_ik_retur(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: hpp_ik_retur_del(character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_retur_del(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkodeitem character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  shppsys   VARCHAR;
  icntdt    INTEGER;
  siddtpk   VARCHAR;
  davghd    NUMERIC;
  
  done 	    INT DEFAULT 0;
  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
  djmllama  NUMERIC;
  djmlsisa  NUMERIC;
  
BEGIN

	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
	-- by ugi 15.6.17
	-- pemisahan trs biasa dan konsi, perbaikan transfer
	
	SELECT SUM(tbl_item_ikret.jumlahdasar) INTO djmllama
	FROM tbl_item_ikret
	WHERE tbl_item_ikret.kodeitem = pkodeitem AND tbl_item_ikret.iddetailtrs = pidtrs;

	SELECT SUM(tbl_item_im.sisa) INTO djmlsisa
	FROM tbl_item_im
	INNER JOIN tbl_item_ik ON (tbl_item_im.iddetail = tbl_item_ik.iddetailim)
	WHERE tbl_item_im.kodeitem = pkodeitem AND 
	tbl_item_ik.iddetailtrs = pidtrsjual;
	
	--RAISE 'idtrs = % , %, %, %' , pidtrsjual, pidtrs, djmlsisa, djmllama;

	IF (djmlsisa - djmllama) < 0 THEN
		RAISE 'Maaf Item : % tidak dapat diubah/dihapus karena barang yang diretur telah dikembalikan atau dijual kembali. ' , pkodeitem;
	END IF; 
	
	FOR recData IN (

		SELECT iddetailik,kodeitem,jumlahdasar,iddetailtrs, origin_iddt, origin_tipe, ori_iddetail, ori_tipe FROM tbl_item_ikret
		WHERE (iddetailtrs = pidtrs)

	) LOOP		
		
		UPDATE tbl_item_ik SET 
		jmlretur = jmlretur - recData.jumlahdasar			
		WHERE iddetail = recData.iddetailik;


		UPDATE tbl_item_im SET 
		rekeluar = rekeluar - recData.jumlahdasar,
		sisa = ((masuk - (keluar+transfer)) + (rekeluar - recData.jumlahdasar)) - remasuk
		WHERE iddetail IN (SELECT iddetailim FROM tbl_item_ik WHERE iddetail = recData.iddetailik);

		--update iddt asal--
		UPDATE tbl_item_im SET 
		rekeluar_konsi = rekeluar_konsi - recData.jumlahdasar,
		sisa_konsi = ((masuk - keluar_konsi) + (rekeluar_konsi - recData.jumlahdasar)) - remasuk
		WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
	

	END LOOP;
	
		
	DELETE FROM tbl_item_ikret WHERE iddetailtrs = pidtrs;

	-- 
		
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_ik_retur_del(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkodeitem character varying) OWNER TO sysi5adm;

--
-- Name: hpp_ik_retur_flex(character varying, character varying, character varying, timestamp without time zone, character varying, character varying, numeric, character varying, numeric, character varying, numeric, integer, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_retur_flex(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pidetail_ori character varying, ptipe_ori character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  spajakhpp  VARCHAR;
  dxtax NUMERIC; 
  dpjk_im NUMERIC; 
  dpot_im NUMERIC; 
BEGIN


	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --

	siddetail = pidetail || '-trs';
	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	dhrgdasar = getlastupdhp(pkodeitem);
	sstdasar  = getitemsatuandasar(pkodeitem);

	SELECT tbl_ikdt.potongan, tbl_ikdt.pajak 
	INTO dpot_im, dpjk_im 
	FROM tbl_ikdt 
	WHERE tbl_ikdt.iddetail = pidetail AND tbl_ikdt.notransaksi = pnotrs;
	
	-- cek konfigurasi sistem --
	SELECT confvalue INTO spajakhpp
	FROM tbl_conf 
	WHERE confname = 'PJKPPN_TO_HPP';

	dhrgdasar = dhrgdasar - (dhrgdasar * (dpot_im/100));

	IF (spajakhpp = '1') THEN

		dxtax = 100 + dpjk_im;
		dhrgdasar = ((100/dxtax) * dhrgdasar);
				
	END IF;
	
	--UPDATE tbl_imdt SET jmlmasuk=djmldasar,satuandsr=sstdasar,hargadsr=dhrgdasar,
	--		       jmlsisa=(djmldasar+jmlrkeluar)-jmlkeluar-jmlrmasuk
	--WHERE iddetail = pidetail;

IF (ptipe = 'KI') THEN

	INSERT INTO tbl_item_im
	(iddetail,iddetailtrs,notransaksi,kodekantor,tanggal,tipe,matauang,
	rate,kodeitem,jumlahdasar,satuandasar,hargadasar,masuk,
	keluar, sisa, sisa_konsi, flagavg,tgl_trs, ori_iddetail, ori_tipe)

	VALUES(siddetail, pidetail, pnotrs, pkantor, ptanggal, ptipe, pmu,
	prate, pkodeitem, djmldasar, sstdasar, dhrgdasar, djmldasar,
	0, djmldasar, djmldasar, 0, NOW(), siddetail, ptipe);  

ELSE

	INSERT INTO tbl_item_im
	(iddetail,iddetailtrs,notransaksi,kodekantor,tanggal,tipe,matauang,
	rate,kodeitem,jumlahdasar,satuandasar,hargadasar,masuk,
	keluar, sisa, flagavg,tgl_trs, ori_iddetail, ori_tipe)

	VALUES(siddetail, pidetail, pnotrs, pkantor, ptanggal, ptipe, pmu,
	prate, pkodeitem, djmldasar, sstdasar, dhrgdasar, djmldasar,
	0, djmldasar, 0, NOW(), pidetail_ori, ptipe_ori);  

END IF;
				
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_ik_retur_flex(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pidetail_ori character varying, ptipe_ori character varying) OWNER TO sysi5adm;

--
-- Name: hpp_ik_retur_flex_v3(character varying, character varying, character varying, timestamp without time zone, character varying, character varying, numeric, character varying, numeric, character varying, numeric, integer, character varying, character varying, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_retur_flex_v3(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pidetail_ori character varying, ptipe_ori character varying, pkonversi numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  spajakhpp  VARCHAR;
  dxtax NUMERIC; 
  dpjk_im NUMERIC; 
  dpot_im NUMERIC; 
BEGIN


	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --

	siddetail = pidetail || '-trs';
	-- dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = pkonversi * pjumlah;
	djmldasar = ROUND(djmldasar, 3); -- FIX 28.08.19
	
	dhrgdasar = getlastupdhp(pkodeitem);
	sstdasar  = getitemsatuandasar(pkodeitem);

	SELECT tbl_ikdt.potongan, tbl_ikdt.pajak 
	INTO dpot_im, dpjk_im 
	FROM tbl_ikdt 
	WHERE tbl_ikdt.iddetail = pidetail AND tbl_ikdt.notransaksi = pnotrs;
	
	-- cek konfigurasi sistem --
	SELECT confvalue INTO spajakhpp
	FROM tbl_conf 
	WHERE confname = 'PJKPPN_TO_HPP';

	dhrgdasar = dhrgdasar - (dhrgdasar * (dpot_im/100));

	IF (spajakhpp = '1') THEN

		dxtax = 100 + dpjk_im;
		dhrgdasar = ((100/dxtax) * dhrgdasar);
				
	END IF;
	
	--UPDATE tbl_imdt SET jmlmasuk=djmldasar,satuandsr=sstdasar,hargadsr=dhrgdasar,
	--		       jmlsisa=(djmldasar+jmlrkeluar)-jmlkeluar-jmlrmasuk
	--WHERE iddetail = pidetail;

IF (ptipe = 'KI') THEN

	INSERT INTO tbl_item_im
	(iddetail,iddetailtrs,notransaksi,kodekantor,tanggal,tipe,matauang,
	rate,kodeitem,jumlahdasar,satuandasar,hargadasar,masuk,
	keluar, sisa, sisa_konsi, flagavg,tgl_trs, ori_iddetail, ori_tipe)

	VALUES(siddetail, pidetail, pnotrs, pkantor, ptanggal, ptipe, pmu,
	prate, pkodeitem, djmldasar, sstdasar, dhrgdasar, djmldasar,
	0, djmldasar, djmldasar, 0, NOW(), siddetail, ptipe);  

ELSE

	INSERT INTO tbl_item_im
	(iddetail,iddetailtrs,notransaksi,kodekantor,tanggal,tipe,matauang,
	rate,kodeitem,jumlahdasar,satuandasar,hargadasar,masuk,
	keluar, sisa, flagavg,tgl_trs, ori_iddetail, ori_tipe)

	VALUES(siddetail, pidetail, pnotrs, pkantor, ptanggal, ptipe, pmu,
	prate, pkodeitem, djmldasar, sstdasar, dhrgdasar, djmldasar,
	0, djmldasar, 0, NOW(), pidetail_ori, ptipe_ori);  

END IF;
				
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_ik_retur_flex_v3(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pidetail_ori character varying, ptipe_ori character varying, pkonversi numeric) OWNER TO sysi5adm;

--
-- Name: hpp_ik_retur_v3(character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, integer, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_retur_v3(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer, pkonversi numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  -- sstdasar  VARCHAR;
  shppsys   VARCHAR;
  icntdt    INTEGER;
  siddtpk   VARCHAR;
  davghd    NUMERIC;
  done 	    INT DEFAULT 0;
  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
  djmllama  NUMERIC;
  djmlsisa  NUMERIC;

  ----
  djmltagihdsr NUMERIC;
  
  djmljual  	NUMERIC;
  djmlsdhretur	NUMERIC;
  ssatuanjual	VARCHAR;

BEGIN
	
	-- 12.7.16 ck. Perbaikan bug jika retur bukan dari gudang jualnya.
	-- cek dulu apakah barang terjual sesuai dengan gudang/tidak
	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
	-- by ugi 15.6.17
	-- pemisahan trs biasa dan konsi, perbaikan transfer
	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --

	-- dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = pkonversi * pjumlah;
	djmldasar = ROUND(djmldasar, 3); -- FIX 28.08.19
	-- sstdasar  = getitemsatuandasar(pkodeitem);

	SELECT tbl_item.hppsys INTO shppsys
	FROM tbl_item
	WHERE tbl_item.kodeitem = pkodeitem;

	-- cek stok dulu --

	SELECT COALESCE(SUM(tbl_item_ik.jumlahdasar - tbl_item_ik.jmlretur),0) INTO dsisastok
	FROM tbl_item_ik
	WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailtrs = pidtrsjual)
	AND tbl_item_ik.kodekantor = pkantor;

	SELECT COALESCE(SUM(tbl_item_ikret.jumlahdasar),0) INTO djmllama
	FROM tbl_item_ikret
	INNER JOIN tbl_item_ik ON (tbl_item_ik.iddetail = tbl_item_ikret.iddetailik)
	WHERE tbl_item_ikret.kodeitem = pkodeitem AND tbl_item_ikret.iddetailtrs = pidtrs
	AND tbl_item_ik.kodekantor = pkantor;

	SELECT COALESCE(SUM(tbl_item_im.sisa),0) INTO djmlsisa
	FROM tbl_item_im
	INNER JOIN tbl_item_ik ON (tbl_item_im.iddetail = tbl_item_ik.iddetailim)
	WHERE tbl_item_im.kodeitem = pkodeitem AND 
	tbl_item_ik.iddetailtrs = pidtrsjual AND tbl_item_ik.kodekantor = pkantor;

	SELECT jmlretur, jumlah, satuan INTO djmlsdhretur, djmljual, ssatuanjual
	FROM tbl_ikdt
	INNER JOIN tbl_ikhd ON (tbl_ikhd.notransaksi = tbl_ikdt.notransaksi)
	WHERE (kodeitem = pkodeitem) AND (iddetail = pidtrsjual) ;
	--AND tbl_ikhd.kantordari = pkantor;

	SELECT COALESCE(SUM(tbl_item_ik.jmlkotagih),0) INTO djmltagihdsr 
	FROM tbl_item_ik
	WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailtrs = pidtrsjual)
	AND tbl_item_ik.kodekantor = pkantor;

	
	djmllama = COALESCE(djmllama, 0);
	djmljual = djmljual * getjumlahsatuan(pkodeitem, ssatuanjual);
	
	--RAISE '%, %, %, %', djmljual, djmlsdhretur, djmllama, djmldasar;
	
	--IF (((djmljual - djmlsdhretur) + djmllama) - djmldasar) < 0 THEN

	--    RAISE 'RT01=Maaf Item : % tidak cukup untuk di retur.' , pkodeitem;       

	--END IF;
  
	
	IF ((dsisastok + djmllama) - djmldasar) < 0 THEN

		RAISE 'MST01=Maaf Item : % tidak cukup untuk di retur. ' , pkodeitem;

	END IF;

	IF (djmlsisa - djmllama) < 0 THEN

		RAISE 'Maaf Item : % tidak dapat diubah/dihapus karena barang yang diretur telah dikembalikan atau dijual kembali' , pkodeitem;

	END IF; 

	--RAISE 'dsisastok %, djmllama %, djmldasar %, djmltagihdasar = %', dsisastok, djmllama, djmldasar, djmltagihdsr;

	IF ((dsisastok + djmllama) - djmldasar) < djmltagihdsr THEN
		RAISE 'Maaf Item : % tidak dapat di retur karena telah terjadi tagihan atau tidak cukup untuk di retur' , pkodeitem;

	END IF;
	
	FOR recData IN (

		SELECT iddetailik,kodeitem,jumlahdasar,iddetailtrs, origin_iddt, origin_tipe, ori_iddetail, ori_tipe FROM tbl_item_ikret
		WHERE (iddetailtrs = pidtrs)

	) LOOP		

		UPDATE tbl_item_ik SET 
		jmlretur = jmlretur - recData.jumlahdasar			
		WHERE iddetail = recData.iddetailik;


		UPDATE tbl_item_im SET 
		rekeluar = rekeluar - recData.jumlahdasar,
		sisa = ((masuk - (keluar+transfer)) + (rekeluar - recData.jumlahdasar)) - remasuk
		WHERE iddetail IN (SELECT iddetailim FROM tbl_item_ik WHERE iddetail = recData.iddetailik);

		--update iddt asal--
		UPDATE tbl_item_im SET 
		rekeluar_konsi = rekeluar_konsi - recData.jumlahdasar,
		sisa_konsi = ((masuk - keluar_konsi) + (rekeluar_konsi - recData.jumlahdasar)) - remasuk
		WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
		
		

	END LOOP;		

	DELETE FROM tbl_item_ikret WHERE iddetailtrs = pidtrs;

	icntdt = 0;

	FOR recData IN (

		SELECT tbl_item_ik.iddetail, tbl_item_ik.notransaksi, tbl_item_ik.tanggal,
		tbl_item_ik.kodeitem, tbl_item_ik.jumlahdasar, tbl_item_ik.satuandasar,
		tbl_item_ik.hargadasar, tbl_item_ik.jmlretur, (tbl_item_ik.jumlahdasar - tbl_item_ik.jmlretur) as sisa,
		tbl_item_ik.origin_iddt, tbl_item_ik.origin_tipe, tbl_item_ik.ori_iddetail, tbl_item_ik.ori_tipe
		FROM tbl_item_ik
		WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailtrs = pidtrsjual) AND ((tbl_item_ik.jumlahdasar - tbl_item_ik.jmlretur) > 0)

		ORDER BY tbl_item_ik.tanggal,tbl_item_ik.iddetail		

	) LOOP
	
		icntdt = icntdt + 1;
		siddtpk = pidtrs || '-' || icntdt;
		dsisa = recData.sisa;
		EXIT WHEN done = 1;
	
		IF (dsisa >= djmldasar) THEN

			djmlupd = djmldasar;
			djmldasar = djmldasar - djmlupd;
			done = 1;
		
		ELSE
			djmlupd = dsisa;
			djmldasar = djmldasar - djmlupd;
			done = 0;

		END IF;

		INSERT INTO tbl_item_ikret(iddetail, iddetailik, iddetailtrs, 
		notransaksi, kodeitem, jumlahdasar, hargadasar, ori_iddetail, ori_tipe)
		VALUES(siddtpk, recData.iddetail, pidtrs, pnotrs, pkodeitem,djmlupd,
		recData.hargadasar, recData.ori_iddetail, recData.ori_tipe);			

		UPDATE tbl_item_ik SET 
		jmlretur = jmlretur + djmlupd		
		WHERE iddetail = recData.iddetail;

		UPDATE tbl_item_im SET 
		rekeluar = rekeluar + djmlupd,
		sisa = ((masuk - (keluar+transfer)) + (rekeluar + djmlupd)) - remasuk
		WHERE iddetail IN (SELECT iddetailim FROM tbl_item_ik WHERE iddetail = recData.iddetail);

		--update iddt asal--
		UPDATE tbl_item_im SET 
		rekeluar_konsi = rekeluar_konsi + djmlupd,
		sisa_konsi = ((masuk - keluar_konsi) + (rekeluar_konsi + djmlupd)) - remasuk
		WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
		


	END LOOP;

	RETURN 0;

	

END;

$$;


ALTER FUNCTION public.hpp_ik_retur_v3(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer, pkonversi numeric) OWNER TO sysi5adm;

--
-- Name: hpp_ik_returserial(character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, character varying, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_returserial(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pserial character varying, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  shppsys   VARCHAR;
  icntdt    INTEGER;
  siddtpk   VARCHAR;
  davghd    NUMERIC;
  idtrs_ser VARCHAR;
  iddet_ser  VARCHAR;
  
  done 	    INT DEFAULT 0;
  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
  djmllama  NUMERIC;
  djmlsisa  NUMERIC;
  
  
BEGIN

	-- edited by cok = 10/7/15 --
	-- idtrs_ser, pserial --
	-- edited by cok = 23/7/15 --
	-- iddet_ser
	-- edited by cok = 12.7.15
	-- perbaikan bug jika retur tidak sesuai dengan gudang yang dijual
	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --

	
	idtrs_ser = pserial || '-' || pidtrs;
	iddet_ser = pserial || '-' || pidtrsjual;
	
	djmldasar = pjumlah;
	sstdasar  = getitemsatuandasar(pkodeitem);

	
	SELECT COALESCE(SUM(tbl_item_ik.jumlahdasar - tbl_item_ik.jmlretur),0) INTO dsisastok
	FROM tbl_item_ik
	WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailtrs = pidtrsjual)
	AND tbl_item_ik.kodekantor = pkantor;
	
	SELECT COALESCE(SUM(tbl_item_ikret.jumlahdasar),0) INTO djmllama
	FROM tbl_item_ikret
	INNER JOIN tbl_item_ik ON (tbl_item_ik.iddetail = tbl_item_ikret.iddetailik)
	WHERE tbl_item_ikret.kodeitem = pkodeitem AND tbl_item_ikret.iddetailtrs = idtrs_ser
	AND tbl_item_ik.kodekantor = pkantor;

	SELECT COALESCE(SUM(tbl_item_im.sisa),0) INTO djmlsisa
	FROM tbl_item_im
	INNER JOIN tbl_item_ik ON (tbl_item_im.iddetail = tbl_item_ik.iddetailim)
	WHERE tbl_item_im.kodeitem = pkodeitem AND 
	tbl_item_ik.iddetailtrs = pidtrsjual AND tbl_item_ik.kodekantor = pkantor;

	
	
	IF ((dsisastok + djmllama) - djmldasar) < 0 THEN
		RAISE 'Maaf Item : % tidak cukup untuk di retur. ' , pkodeitem;
	END IF;

	IF (djmlsisa - djmllama) < 0 THEN
		RAISE 'Maaf Item : % tidak dapat diubah/dihapus karena telah barang yang diretur telah dikembalikan atau dijual kembali' , pkodeitem;
	END IF; 

	
	FOR recData IN (

		SELECT iddetailik,kodeitem,jumlahdasar,iddetailtrs, origin_iddt, origin_tipe, ori_iddetail, ori_tipe FROM tbl_item_ikret
		WHERE (iddetailtrs = idtrs_ser)

	) LOOP		
		
		UPDATE tbl_item_ik SET 
		jmlretur = jmlretur - recData.jumlahdasar			
		WHERE iddetail = recData.iddetailik;


		UPDATE tbl_item_im SET 
		rekeluar = rekeluar - recData.jumlahdasar,
		sisa = ((masuk - (keluar+transfer)) + (rekeluar - recData.jumlahdasar)) - remasuk
		WHERE iddetail IN (SELECT iddetailim FROM tbl_item_ik WHERE iddetail = recData.iddetailik);

		--update iddt asal--
		UPDATE tbl_item_im SET 
		rekeluar_konsi = rekeluar_konsi - recData.jumlahdasar,
		sisa_konsi = ((masuk - keluar_konsi) + (rekeluar_konsi - recData.jumlahdasar)) - remasuk
		WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
	

	END LOOP;


	
	icntdt = 0;

		
	FOR recData IN (

		
		SELECT tbl_item_ik.iddetail, tbl_item_ik.notransaksi, tbl_item_ik.tanggal,
		tbl_item_ik.kodeitem, tbl_item_ik.jumlahdasar, tbl_item_ik.satuandasar,
		tbl_item_ik.hargadasar, tbl_item_ik.jmlretur, (tbl_item_ik.jumlahdasar - tbl_item_ik.jmlretur) as sisa,
		tbl_item_ik.origin_iddt, tbl_item_ik.origin_tipe, tbl_item_ik.ori_iddetail, tbl_item_ik.ori_tipe
		FROM tbl_item_ik
		WHERE (tbl_item_ik.kodeitem = pkodeitem) AND (tbl_item_ik.iddetailserial = iddet_ser) AND ((tbl_item_ik.jumlahdasar - tbl_item_ik.jmlretur) > 0)
		ORDER BY tbl_item_ik.tanggal,tbl_item_ik.iddetail
		
		
	) LOOP

		icntdt = icntdt + 1;
		siddtpk = idtrs_ser || '-' || icntdt;
		
		dsisa = recData.sisa;
		
		EXIT WHEN done = 1;
		
		IF (dsisa >= djmldasar) THEN
		
			djmlupd = djmldasar;
			djmldasar = djmldasar - djmlupd;
			done = 1;
			
		ELSE

			djmlupd = dsisa;
			djmldasar = djmldasar - djmlupd;
			done = 0;
			
		END IF;

		--RAISE 'ID = %' , recData.iddetail;
			
		INSERT INTO tbl_item_ikret(iddetail, iddetailik, iddetailtrs, 
		notransaksi, kodeitem, jumlahdasar, hargadasar, ori_iddetail, ori_tipe)
		VALUES(siddtpk, recData.iddetail, pidtrs, pnotrs, pkodeitem,djmlupd,
		recData.hargadasar, recData.ori_iddetail, recData.ori_tipe);			

		UPDATE tbl_item_ik SET 
		jmlretur = jmlretur + djmlupd		
		WHERE iddetail = recData.iddetail;
		
		UPDATE tbl_item_im SET 
		rekeluar = rekeluar + djmlupd,
		sisa = ((masuk - (keluar+transfer)) + (rekeluar + djmlupd)) - remasuk
		WHERE iddetail IN (SELECT iddetailim FROM tbl_item_ik WHERE iddetail = recData.iddetail);

		--update iddt asal--
		UPDATE tbl_item_im SET 
		rekeluar_konsi = rekeluar_konsi + djmlupd,
		sisa_konsi = ((masuk - keluar_konsi) + (rekeluar_konsi + djmlupd)) - remasuk
		WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;

	END LOOP;

	
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_ik_returserial(pidtrs character varying, pnotrs character varying, pidtrsjual character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pserial character varying, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: hpp_ik_up_retflex(character varying, character varying, character varying, timestamp without time zone, character varying, character varying, numeric, character varying, numeric, character varying, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_up_retflex(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  dmasuk NUMERIC;
  dkeluar NUMERIC;
  dtransfer NUMERIC;
  dremasuk NUMERIC; 
  drekeluar NUMERIC; 
  dsisa NUMERIC; 
  spajakhpp  VARCHAR;
  dpot_im NUMERIC;
  dpjk_im NUMERIC;
  dxtax NUMERIC;
BEGIN
	siddetail = pidetail || '-trs';
	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	dhrgdasar = getlastupdhp(pkodeitem);
	sstdasar  = getitemsatuandasar(pkodeitem);

	SELECT tbl_ikdt.potongan, tbl_ikdt.pajak 
	INTO dpot_im, dpjk_im 
	FROM tbl_ikdt 
	WHERE tbl_ikdt.iddetail = pidetail AND tbl_ikdt.notransaksi = pnotrs;
	
	-- cek konfigurasi sistem --
	SELECT confvalue INTO spajakhpp
	FROM tbl_conf 
	WHERE confname = 'PJKPPN_TO_HPP';

	dhrgdasar = dhrgdasar - (dhrgdasar * (dpot_im/100));

	IF (spajakhpp = '1') THEN

		dxtax = 100 + dpjk_im;
		dhrgdasar = ((100/dxtax) * dhrgdasar);
				
	END IF;

	SELECT masuk , sisa, keluar, transfer, remasuk, rekeluar INTO dmasuk, dsisa, dkeluar, dtransfer, dremasuk, drekeluar
	FROM tbl_item_im
	WHERE (iddetailtrs = pidetail);

	IF ((djmldasar) - ((dkeluar - drekeluar) + dtransfer) - dremasuk) < 0 THEN
		RAISE 'Maaf Item : % tidak diubah atau dihapus, karena telah terjadi transaksi.' , pkodeitem;
	END IF;

	--12.09.18 off untuk antisipasi stok minus
	--IF ((djmldasar + drekeluar) - (dkeluar + dtransfer) - dremasuk) < 0 THEN
	--	RAISE 'Maaf Item : % tidak diubah atau dihapus, karena telah terjadi transaksi.' , pkodeitem;
	--END IF;	

IF (ptipe = 'KI') THEN

	UPDATE tbl_item_im SET 
	notransaksi = pnotrs,kodekantor = pkantor,tanggal = ptanggal, tgl_trs = NOW(), tipe = ptipe, matauang = pmu, --tambah simpan tgl_trs
	rate = prate, kodeitem = pkodeitem, jumlahdasar = djmldasar, satuandasar = sstdasar,hargadasar = dhrgdasar, masuk = djmldasar,
	sisa = (djmldasar + rekeluar) - (keluar + transfer) - remasuk,
	sisa_konsi = (djmldasar + rekeluar_konsi) - (keluar_konsi + transfer) - remasuk_konsi	
	WHERE (iddetailtrs = pidetail);

ELSE

	UPDATE tbl_item_im SET 
	notransaksi = pnotrs,kodekantor = pkantor,tanggal = ptanggal, tgl_trs = NOW(), tipe = ptipe, matauang = pmu, --tambah simpan tgl_trs
	rate = prate, kodeitem = pkodeitem, jumlahdasar = djmldasar, satuandasar = sstdasar,hargadasar = dhrgdasar, masuk = djmldasar,
	sisa = (djmldasar + rekeluar) - (keluar + transfer) - remasuk	
	WHERE (iddetailtrs = pidetail);
	
END IF;
				
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_ik_up_retflex(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: hpp_ik_up_retflex_v3(character varying, character varying, character varying, timestamp without time zone, character varying, character varying, numeric, character varying, numeric, character varying, numeric, integer, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_up_retflex_v3(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pkonversi numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  dmasuk NUMERIC;
  dkeluar NUMERIC;
  dtransfer NUMERIC;
  dremasuk NUMERIC; 
  drekeluar NUMERIC; 
  dsisa NUMERIC; 
  spajakhpp  VARCHAR;
  dpot_im NUMERIC;
  dpjk_im NUMERIC;
  dxtax NUMERIC;
BEGIN

	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --

	siddetail = pidetail || '-trs';
	-- dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = pkonversi * pjumlah;
	djmldasar = ROUND(djmldasar, 3); -- FIX 28.08.19
	
	dhrgdasar = getlastupdhp(pkodeitem);
	sstdasar  = getitemsatuandasar(pkodeitem);

	SELECT tbl_ikdt.potongan, tbl_ikdt.pajak 
	INTO dpot_im, dpjk_im 
	FROM tbl_ikdt 
	WHERE tbl_ikdt.iddetail = pidetail AND tbl_ikdt.notransaksi = pnotrs;
	
	-- cek konfigurasi sistem --
	SELECT confvalue INTO spajakhpp
	FROM tbl_conf 
	WHERE confname = 'PJKPPN_TO_HPP';

	dhrgdasar = dhrgdasar - (dhrgdasar * (dpot_im/100));

	IF (spajakhpp = '1') THEN

		dxtax = 100 + dpjk_im;
		dhrgdasar = ((100/dxtax) * dhrgdasar);
				
	END IF;

	SELECT masuk , sisa, keluar, transfer, remasuk, rekeluar INTO dmasuk, dsisa, dkeluar, dtransfer, dremasuk, drekeluar
	FROM tbl_item_im
	WHERE (iddetailtrs = pidetail);

	IF ((djmldasar) - ((dkeluar - drekeluar) + dtransfer) - dremasuk) < 0 THEN
		RAISE 'Maaf Item : % tidak diubah atau dihapus, karena telah terjadi transaksi.' , pkodeitem;
	END IF;

	--12.09.18 off untuk antisipasi stok minus
	--IF ((djmldasar + drekeluar) - (dkeluar + dtransfer) - dremasuk) < 0 THEN
	--	RAISE 'Maaf Item : % tidak diubah atau dihapus, karena telah terjadi transaksi.' , pkodeitem;
	--END IF;	

IF (ptipe = 'KI') THEN

	UPDATE tbl_item_im SET 
	notransaksi = pnotrs,kodekantor = pkantor,tanggal = ptanggal, tgl_trs = NOW(), tipe = ptipe, matauang = pmu, --tambah simpan tgl_trs
	rate = prate, kodeitem = pkodeitem, jumlahdasar = djmldasar, satuandasar = sstdasar,hargadasar = dhrgdasar, masuk = djmldasar,
	sisa = (djmldasar + rekeluar) - (keluar + transfer) - remasuk,
	sisa_konsi = (djmldasar + rekeluar_konsi) - (keluar_konsi + transfer) - remasuk_konsi	
	WHERE (iddetailtrs = pidetail);

ELSE

	UPDATE tbl_item_im SET 
	notransaksi = pnotrs,kodekantor = pkantor,tanggal = ptanggal, tgl_trs = NOW(), tipe = ptipe, matauang = pmu, --tambah simpan tgl_trs
	rate = prate, kodeitem = pkodeitem, jumlahdasar = djmldasar, satuandasar = sstdasar,hargadasar = dhrgdasar, masuk = djmldasar,
	sisa = (djmldasar + rekeluar) - (keluar + transfer) - remasuk	
	WHERE (iddetailtrs = pidetail);
	
END IF;
				
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_ik_up_retflex_v3(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pkonversi numeric) OWNER TO sysi5adm;

--
-- Name: hpp_ik_v3(character varying, character varying, timestamp without time zone, character varying, character varying, character varying, numeric, character varying, integer, integer, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ik_v3(pidtrs character varying, pnotrs character varying, ptanggal timestamp without time zone, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer, ptransfer integer, pkonversi numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  shppsys   VARCHAR;
  icntdt    INTEGER;
  siddtpk   VARCHAR;
  davghd    NUMERIC;
  
  done 	    INT DEFAULT 0;
  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
	dsisastok_konsi NUMERIC;
  djmltransfer NUMERIC;
  djmllama  NUMERIC;
  djmlretur NUMERIC;
  djmlretur2 NUMERIC;
  diretur NUMERIC;
  djmlkotagih NUMERIC;
  dtransferlaku NUMERIC;
  
  dtotalhpp NUMERIC;
  
BEGIN
	
	-- newdb 6 --
	
	-- by ck. 8.12.15 update agar fungsi dapat memberikan return akhir total hpp --
	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
	-- by ugi. 15.02.17 
	-- simpan nilai jml retur dan jml tagih sebelumnya untuk disimpan kembali ke tbl_item_ik <*BATAL
	-- diganti hanya isi pesan jmltagih
	-- by ugi 15.6.17
	-- split trs standar dan konsi, dan perbaikan transfer
	
	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --
	
	dtotalhpp = 0;
	--dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = pkonversi * pjumlah; --pke konversi dari jmlkonversi
	sstdasar  = getitemsatuandasar(pkodeitem);

	djmldasar = ROUND(djmldasar, pdesdigit);

	SELECT tbl_item.hppsys INTO shppsys
	FROM tbl_item
	WHERE tbl_item.kodeitem = pkodeitem;

	-- cek stok dulu --
	-- add by ugi 22.2.17 cek jmltransfer --
	
	---IM---
	SELECT COALESCE(SUM(COALESCE(tbl_item_im.sisa, 0)),0) AS sisa,-- COALESCE(SUM(COALESCE(tbl_item_im.rekeluar, 0)),0) AS rekeluar,
	COALESCE(SUM(COALESCE(tbl_item_im.sisa_konsi, 0)),0) INTO dsisastok, dsisastok_konsi	
	FROM tbl_item_im 
	WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.kodekantor = pkantor) AND (tbl_item_im.tanggal < ptanggal);--tambah cek tanggal 

	-- add 23.2.17 cek transfer hanya untuk yg bukan transaksi transfer item --
	djmltransfer = 0;
	IF (ptransfer) = 0 THEN

		SELECT COALESCE(SUM(COALESCE(tbl_item_im.transfer, 0)),0) AS transfer INTO djmltransfer	
		FROM tbl_item_im 
		WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.kodekantor = pkantor) AND (tbl_item_im.tanggal < ptanggal); --tambah cek tanggal 

	END IF;
	---IM---
	
	---IK--- modif dwita , tambah cek tanggal 
	SELECT COALESCE(SUM(COALESCE(tbl_item_ik.jumlahdasar, 0)),0), 
	COALESCE(SUM(COALESCE(tbl_item_ik.jmlretur, 0)),0),
	COALESCE(SUM(COALESCE(tbl_item_ik.jmlkotagih, 0)),0) INTO djmllama,djmlretur,djmlkotagih
	FROM tbl_item_ik
	INNER JOIN tbl_item_im ON (tbl_item_ik.iddetailim = tbl_item_im.iddetail)
	WHERE (tbl_item_ik.iddetailtrs = pidtrs) AND (tbl_item_im.tanggal < ptanggal); 
	---IK---

	--CEK ADA RETUR--
	SELECT tbl_item_ik.jmlretur INTO diretur 
	FROM tbl_item_ik WHERE tbl_item_ik.iddetailtrs = pidtrs;

	djmlretur2 = 0;
	IF (diretur) > 0 THEN
		RAISE '(IK)Maaf Stok Item : % tidak dapat diubah karena telah terjadi retur. ' , pkodeitem;
	ELSE
		--JIKA TIDAK ADA RETUR--
		--CEK RETUR DIBAWAHNYA--
		SELECT COALESCE(SUM(COALESCE(tbl_item_ikret.jumlahdasar, 0)),0) AS jmlretur INTO djmlretur2
                FROM tbl_item_ikret 
        	INNER JOIN tbl_ikhd ON(tbl_ikhd.notransaksi = tbl_item_ikret.notransaksi) 
        	WHERE (tbl_item_ikret.kodeitem = pkodeitem) AND (tbl_ikhd.tanggal > ptanggal) AND (tbl_ikhd.kantordari = pkantor);    
		
	END IF;



	IF (((dsisastok + djmllama) - djmldasar) - djmlretur2) < 0 THEN
		RAISE '(IK)Maaf Stok Item : % tidak cukup. Pastikan Stok Item cukup, Silahkan Cek Kartu Stok.  ' , pkodeitem;
		--RAISE '(IK)Maaf Stok Item : % tidak cukup. Pastikan Stok Item cukup, Silahkan Cek Kartu Stok.  dsisastok % + djmllama %) - djmldasar % ) - djmlretur2 % )' , pkodeitem, dsisastok, djmllama, djmldasar, djmlretur2;
	END IF;

	IF (djmlretur) > 0 THEN
		RAISE '(IK)Maaf Stok Item : % tidak dapat diubah karena telah terjadi retur. ' , pkodeitem;
	END IF;

	IF (djmlkotagih) > 0 THEN
		RAISE '(IK)Maaf Stok Item : % tidak dapat diubah karena telah terjadi tagihan. ' , pkodeitem;
	END IF;

	

	FOR recData IN (

		SELECT iddetailim,kodeitem,jumlahdasar,iddetailtrs, origin_iddt, origin_tipe, ori_iddetail, ori_tipe FROM tbl_item_ik
		WHERE (iddetailtrs = pidtrs)

	) LOOP		

		IF (ptransfer) = 0 THEN
		
			UPDATE tbl_item_im SET 
			keluar = keluar - recData.jumlahdasar, 
			sisa = (masuk + rekeluar) - (((keluar+transfer) - recData.jumlahdasar) + remasuk)		
			WHERE iddetail = recData.iddetailim;
			
			-- update origin --
			UPDATE tbl_item_im SET 
			keluar_konsi = keluar_konsi - recData.jumlahdasar, 
			sisa_konsi = (masuk + rekeluar_konsi) - (((keluar_konsi) - recData.jumlahdasar) + remasuk)			
			WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;


		ELSEIF (ptransfer) = 1 THEN
		
			UPDATE tbl_item_im SET 
			transfer = transfer - recData.jumlahdasar,
			sisa = (masuk + rekeluar) - (((keluar+transfer) - recData.jumlahdasar) + remasuk)
			WHERE iddetail = recData.iddetailim;
		END IF;


	END LOOP;
		
	DELETE FROM tbl_item_ik WHERE iddetailtrs = pidtrs;

	-- 
	icntdt = 0;
	IF (shppsys = '1') THEN -- fifo --
		

		FOR recData IN (

			--19/08/2019 tambah cek referensi retur 

			/* ini bugs kondisi where sisa > 0 tidak berjalan
			SELECT  tbl_item_im.notransaksi,tbl_item_im.tanggal, tbl_item_im.hargadasar, 
				tbl_item_im.sisa - COALESCE(SUM(COALESCE(tbl_ref_retur.jumlah, 0)) - tbl_item_im.remasuk ,0) as sisa,
				tbl_item_im.iddetail,tbl_item_im.iddetailtrs, tbl_item_im.satuandasar, tbl_item_im.sisa_konsi, tbl_item_im.tipe,
				tbl_item_im.origin_iddt, tbl_item_im.origin_tipe, tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe
			FROM tbl_item_im
			LEFT JOIN tbl_ref_retur ON (tbl_ref_retur.iddetailim = tbl_item_im.iddetailtrs)
			WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.kodekantor = pkantor) AND (sisa > 0 ) 

			GROUP BY tbl_item_im.notransaksi, tbl_item_im.tanggal, tbl_item_im.hargadasar, tbl_item_im.sisa ,
				tbl_item_im.iddetail,tbl_item_im.iddetailtrs, tbl_item_im.satuandasar, tbl_item_im.sisa_konsi, tbl_item_im.tipe,
				tbl_item_im.origin_iddt, tbl_item_im.origin_tipe, tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe	
				ORDER BY tbl_item_im.tanggal
			*/

			SELECT * FROM (SELECT tbl_item_im.notransaksi,tbl_item_im.tanggal, tbl_item_im.hargadasar, 
				tbl_item_im.sisa - COALESCE(SUM(COALESCE(tbl_ref_retur.jumlah, 0)) - tbl_item_im.remasuk ,0) as sisa,
				tbl_item_im.iddetail,tbl_item_im.iddetailtrs, tbl_item_im.satuandasar, tbl_item_im.sisa_konsi, tbl_item_im.tipe,
				tbl_item_im.origin_iddt, tbl_item_im.origin_tipe, tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe
			FROM tbl_item_im
			LEFT JOIN tbl_ref_retur ON (tbl_ref_retur.iddetailim = tbl_item_im.iddetailtrs)
			WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.kodekantor = pkantor) -- AND (sisa > 0 ) 

			GROUP BY tbl_item_im.notransaksi, tbl_item_im.tanggal, tbl_item_im.hargadasar, tbl_item_im.sisa ,
				tbl_item_im.iddetail,tbl_item_im.iddetailtrs, tbl_item_im.satuandasar, tbl_item_im.sisa_konsi, tbl_item_im.tipe,
				tbl_item_im.origin_iddt, tbl_item_im.origin_tipe, tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe	
				ORDER BY tbl_item_im.tanggal) tbl_tmp WHERE (sisa > 0) 
				
		) LOOP


			icntdt = icntdt + 1;
			siddtpk = pidtrs || '-' || icntdt;
			
			dsisa = recData.sisa;
			
			EXIT WHEN done = 1;

			IF (dsisa >= djmldasar) THEN
			
				djmlupd = djmldasar;
				djmldasar = djmldasar - djmlupd;
				done = 1;
				
			ELSE

				djmlupd = dsisa;
				djmldasar = djmldasar - djmlupd;
				done = 0;
			END IF;
				
			INSERT INTO tbl_item_ik(IDDetailIM,NoTransaksi,KodeKantor,
			KodeItem,JumlahDasar,HargaDasar,Tipe, SatuanDasar,iddetailtrs,iddetail,tanggal, --jmlretur, jmlkotagih, 
			origin_tipe, origin_iddt, ori_iddetail, ori_tipe)
			VALUES(recData.iddetail,pnotrs,pkantor,pkodeitem,djmlupd,
			recData.hargadasar,ptipe,recData.satuandasar,pidtrs,siddtpk,ptanggal, --djmlretur, djmlkotagih,
			recData.origin_tipe, recData.origin_iddt, recData.ori_iddetail, recData.ori_tipe);			

			dtotalhpp = dtotalhpp + (recData.hargadasar * djmlupd);

	
						
			
			IF (ptransfer) = 0 THEN
	
				UPDATE tbl_item_im SET 
				keluar = keluar + djmlupd, 
				sisa = (masuk + rekeluar) - (keluar + transfer + remasuk + djmlupd)		
				WHERE iddetail = recData.iddetail;
			
	
				UPDATE tbl_item_im SET 
				keluar_konsi = keluar_konsi + djmlupd, 
				sisa_konsi = (masuk + rekeluar_konsi) - (keluar_konsi + remasuk + djmlupd)			
				WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;

			ELSEIF (ptransfer) = 1 THEN
		
				UPDATE tbl_item_im SET 
				transfer = transfer + djmlupd,		
				sisa = (masuk + rekeluar) - (keluar + transfer + remasuk + djmlupd)
				WHERE iddetail = recData.iddetail;
				

			END IF;

		END LOOP;

	ELSEIF (shppsys = '2') THEN -- lifo --
		

		FOR recData IN (			

			--19/08/2019 tambah cek referensi retur 


			/* ini bugs kondisi where sisa > 0 tidak berjalan
			SELECT  tbl_item_im.notransaksi,tbl_item_im.tanggal, tbl_item_im.hargadasar, 
				tbl_item_im.sisa - COALESCE(SUM(COALESCE(tbl_ref_retur.jumlah, 0)) - tbl_item_im.remasuk ,0) as sisa,
				tbl_item_im.iddetail,tbl_item_im.iddetailtrs, tbl_item_im.satuandasar, tbl_item_im.sisa_konsi, tbl_item_im.tipe,
				tbl_item_im.origin_iddt, tbl_item_im.origin_tipe, tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe
			FROM tbl_item_im
			LEFT JOIN tbl_ref_retur ON (tbl_ref_retur.iddetailim = tbl_item_im.iddetailtrs)
			WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.kodekantor = pkantor) AND (sisa > 0 ) 

			GROUP BY tbl_item_im.notransaksi, tbl_item_im.tanggal, tbl_item_im.hargadasar, tbl_item_im.sisa ,
				tbl_item_im.iddetail,tbl_item_im.iddetailtrs, tbl_item_im.satuandasar, tbl_item_im.sisa_konsi, tbl_item_im.tipe,
				tbl_item_im.origin_iddt, tbl_item_im.origin_tipe, tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe	
				ORDER BY tbl_item_im.tanggal DESC
			*/

			SELECT * FROM (SELECT tbl_item_im.notransaksi,tbl_item_im.tanggal, tbl_item_im.hargadasar, 
				tbl_item_im.sisa - COALESCE(SUM(COALESCE(tbl_ref_retur.jumlah, 0)) - tbl_item_im.remasuk ,0) as sisa,
				tbl_item_im.iddetail,tbl_item_im.iddetailtrs, tbl_item_im.satuandasar, tbl_item_im.sisa_konsi, tbl_item_im.tipe,
				tbl_item_im.origin_iddt, tbl_item_im.origin_tipe, tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe
			FROM tbl_item_im
			LEFT JOIN tbl_ref_retur ON (tbl_ref_retur.iddetailim = tbl_item_im.iddetailtrs)
			WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.kodekantor = pkantor) -- AND (sisa > 0 ) 

			GROUP BY tbl_item_im.notransaksi, tbl_item_im.tanggal, tbl_item_im.hargadasar, tbl_item_im.sisa ,
				tbl_item_im.iddetail,tbl_item_im.iddetailtrs, tbl_item_im.satuandasar, tbl_item_im.sisa_konsi, tbl_item_im.tipe,
				tbl_item_im.origin_iddt, tbl_item_im.origin_tipe, tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe	
				ORDER BY tbl_item_im.tanggal DESC) tbl_tmp WHERE (sisa > 0) 
			
		) LOOP

			icntdt = icntdt + 1;
			siddtpk = pidtrs || '-' || icntdt;
			
			dsisa = recData.sisa;
			
			EXIT WHEN done = 1;
			
			IF (dsisa >= djmldasar) THEN
			
				djmlupd = djmldasar;
				djmldasar = djmldasar - djmlupd;
				done = 1;
				
			ELSE

				djmlupd = dsisa;
				djmldasar = djmldasar - djmlupd;
				done = 0;
				
			END IF;
				
			INSERT INTO tbl_item_ik(IDDetailIM,NoTransaksi,KodeKantor,
			KodeItem,JumlahDasar,HargaDasar,Tipe, SatuanDasar,iddetailtrs,iddetail, --jmlretur, jmlkotagih, 
			tanggal,origin_tipe, origin_iddt, ori_iddetail, ori_tipe)
			VALUES(recData.iddetail,pnotrs,pkantor,pkodeitem,djmlupd,
			recData.hargadasar,ptipe,recData.satuandasar,pidtrs,siddtpk,ptanggal, --djmlretur, djmlkotagih, 
			recData.origin_tipe, recData.origin_iddt, recData.ori_iddetail, recData.ori_tipe);			

			dtotalhpp = dtotalhpp + (recData.hargadasar * djmlupd);
			


			IF (ptransfer) = 0 THEN
		
				UPDATE tbl_item_im SET 
				keluar = keluar + djmlupd, 
				sisa = (masuk + rekeluar) - (keluar + transfer + remasuk + djmlupd)		
				WHERE iddetail = recData.iddetail;

				UPDATE tbl_item_im SET 
				keluar_konsi = keluar_konsi + djmlupd, 
				sisa_konsi = (masuk + rekeluar_konsi) - (keluar_konsi + remasuk + djmlupd)			
				WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;

			ELSEIF (ptransfer) = 1 THEN
			
				UPDATE tbl_item_im SET 
				transfer = transfer + djmlupd,		
				sisa = (masuk + rekeluar) - (keluar + transfer + remasuk + djmlupd)
				WHERE iddetail = recData.iddetail;
				
			END IF;


		END LOOP;

	ELSEIF (shppsys = '3') THEN -- avg --
		
		-- get avg harga --
		SELECT div_value(SUM(tbl_item_im.hargadasar * tbl_item_im.sisa),  SUM(tbl_item_im.sisa),3) INTO davghd
		FROM tbl_imhd
		INNER JOIN tbl_imdt ON (tbl_imhd.notransaksi = tbl_imdt.notransaksi)
		INNER JOIN tbl_item_im ON (tbl_imdt.iddetail = tbl_item_im.iddetailtrs)
		WHERE (tbl_imdt.kodeitem = pkodeitem) AND (tbl_imhd.kodekantor = pkantor)
		HAVING SUM(tbl_item_im.sisa) > 0;		
	
		FOR recData IN (

			
			SELECT tbl_item_im.notransaksi,tbl_item_im.tanggal, tbl_item_im.hargadasar, 
				tbl_item_im.iddetail, tbl_item_im.satuandasar, tbl_item_im.sisa, tbl_item_im.tipe,
				tbl_item_im.origin_iddt, tbl_item_im.origin_tipe, tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe
			FROM tbl_item_im
			WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.kodekantor = pkantor) AND (tbl_item_im.sisa > 0)
			ORDER BY tbl_item_im.tanggal ASC
			

			
		) LOOP

			icntdt = icntdt + 1;
			siddtpk = pidtrs || '-' || icntdt;
			
			dsisa = recData.sisa;
			
			EXIT WHEN done = 1;
			
			IF (dsisa >= djmldasar) THEN
			
				djmlupd = djmldasar;
				djmldasar = djmldasar - djmlupd;
				done = 1;
				
			ELSE

				djmlupd = dsisa;
				djmldasar = djmldasar - djmlupd;
				done = 0;
				
			END IF;
				
			INSERT INTO tbl_item_ik(IDDetailIM,NoTransaksi,KodeKantor,
			KodeItem,JumlahDasar,HargaDasar,Tipe, SatuanDasar,iddetailtrs,iddetail,tanggal, --jmlretur, jmlkotagih,  
			origin_tipe, origin_iddt, ori_iddetail, ori_tipe)
			VALUES(recData.iddetail,pnotrs,pkantor,pkodeitem,djmlupd,
			davghd,ptipe,recData.satuandasar,pidtrs,siddtpk,ptanggal, --djmlretur, djmlkotagih, 
			recData.origin_tipe, recData.origin_iddt, recData.ori_iddetail, recData.ori_tipe);			

			dtotalhpp = dtotalhpp + (recData.hargadasar * djmlupd);
			


			IF (ptransfer) = 0 THEN
		
				UPDATE tbl_item_im SET 
				keluar = keluar + djmlupd, 
				sisa = (masuk + rekeluar) - (keluar + transfer + remasuk + djmlupd)		
				WHERE iddetail = recData.iddetail;

				UPDATE tbl_item_im SET 
				keluar_konsi = keluar_konsi + djmlupd, 
				sisa_konsi = (masuk + rekeluar_konsi) - (keluar_konsi + remasuk + djmlupd)			
				WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;

			ELSEIF (ptransfer) = 1 THEN
			
				UPDATE tbl_item_im SET 
				transfer = transfer + djmlupd,		
				sisa = (masuk + rekeluar) - (keluar + transfer + remasuk + djmlupd)
				WHERE iddetail = recData.iddetail;
				
			END IF;


		END LOOP;

	END IF;
	
	RETURN dtotalhpp;
	
END;
$$;


ALTER FUNCTION public.hpp_ik_v3(pidtrs character varying, pnotrs character varying, ptanggal timestamp without time zone, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer, ptransfer integer, pkonversi numeric) OWNER TO sysi5adm;

--
-- Name: hpp_ikserial(character varying, character varying, timestamp without time zone, character varying, character varying, character varying, numeric, character varying, integer, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ikserial(pidtrs character varying, pnotrs character varying, ptanggal timestamp without time zone, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, pnoserial character varying, pdesdigit integer, phpp numeric, ptransfer integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  

  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  siddetail_ori VARCHAR;
  siddetail_orirakit VARCHAR;
  siddetail_trs_im VARCHAR;
  siddetail_trs_im_ori VARCHAR;
  siddetailrakit VARCHAR;
  siddetailretur VARCHAR;
  sstdasar  VARCHAR;
  shppsys   VARCHAR;
	stipe     VARCHAR;
	stipe_ori     VARCHAR;
  icntdt    INTEGER;
  siddtpk   VARCHAR;
  dserialhp    NUMERIC;
  done 	    INT DEFAULT 0;
  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
  djmltransfer NUMERIC;
  djmllama  NUMERIC;
  djmlretur NUMERIC;
  djmlkotagih NUMERIC;
  dtotalhpp NUMERIC;
BEGIN

	dtotalhpp = 0;
	djmldasar = pjumlah;
	sstdasar  = getitemsatuandasar(pkodeitem);

	-- cok edit
	-- 03/10/2016 --
	-- kondisi harga = phpp ini bikin tidak bisa cek, 
	-- karena harga tersebut bisa berbeda jika memakai desimal. 
	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
        -- by ugi. 15.6.17
        -- update trs biasa dan konsi, perbaikan transfer
        -- by cok. 25.06.2017
        -- update hemat query
        -- bug rj serial
	
		---IM---
	SELECT COALESCE(SUM(COALESCE(tbl_item_im.sisa, 0)),0) AS sisa INTO dsisastok	
	FROM tbl_item_im 
	WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.kodekantor = pkantor);
	


	---IK---
	SELECT COALESCE(SUM(COALESCE(tbl_item_ik.jumlahdasar, 0)),0),
	COALESCE(SUM(COALESCE(tbl_item_ik.jmlretur, 0)),0),
	COALESCE(SUM(COALESCE(tbl_item_ik.jmlkotagih, 0)),0)
	INTO djmllama,djmlretur,djmlkotagih
	FROM tbl_item_ik
	WHERE (tbl_item_ik.iddetailserial = pnoserial|| '-' ||pidtrs);


	--update ugi 20.1.17--

	IF ((dsisastok + djmllama) - djmldasar) < 0 THEN
		RAISE 'Maaf Stok Item : % tidak cukup. ' , pkodeitem;
	END IF;

	IF (djmlretur) > 0 THEN
		RAISE 'Maaf Stok Item : % tidak dapat diubah karena telah terjadi retur. ' , pkodeitem;
	END IF;

	IF (djmlkotagih) > 0 THEN
		RAISE 'Maaf Stok Item : % tidak dapat diubah karena telah terjadi tagihan. ' , pkodeitem;
	END IF;

	
	FOR recData IN (
		SELECT iddetailim,kodeitem,jumlahdasar,iddetailtrs, origin_iddt, origin_tipe,
		ori_iddetail, ori_tipe 		
		FROM tbl_item_ik
		WHERE (iddetailserial = pnoserial|| '-' ||pidtrs)
	) LOOP	


		IF (ptransfer) = 0 THEN	

		
			UPDATE tbl_item_im SET 
			keluar = keluar - recData.jumlahdasar, 
			sisa = (masuk + rekeluar) - (((keluar+transfer) - recData.jumlahdasar) + remasuk)		
			WHERE iddetail = recData.iddetailim;
			
			-- update origin --
			UPDATE tbl_item_im SET 
			keluar_konsi = keluar_konsi - recData.jumlahdasar, 
			sisa_konsi = (masuk + rekeluar_konsi) - (((keluar_konsi) - recData.jumlahdasar) + remasuk)			
			WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
			
		ELSEIF (ptransfer) = 1 THEN
			
			UPDATE tbl_item_im SET 
			transfer = transfer - recData.jumlahdasar,
			sisa = (masuk + rekeluar) - (((keluar+transfer) - recData.jumlahdasar) + remasuk)			
			WHERE iddetail = recData.iddetailim;

		END IF;

	END LOOP;

	DELETE FROM tbl_item_ik WHERE iddetailserial = pnoserial|| '-' ||pidtrs;
	-- 

	

	icntdt = 0;

	-- Cek Serial yg Ready --	
	SELECT tbl_itemserial.iddetail, tbl_itemserial.harga, tbl_itemserial.tipe, tbl_itemserial.origin_iddt, tbl_itemserial.origin_tipe  
	INTO siddetail, dserialhp, stipe, siddetail_ori, stipe_ori
	FROM tbl_itemserial
	WHERE (tbl_itemserial.noserial = pnoserial) AND 
	(tbl_itemserial.kodeitem = pkodeitem) AND (tbl_itemserial.kodekantor = pkantor);

	-- untuk transfer
	IF (stipe_ori = 'TR') THEN
	
		siddetail_ori = pnoserial || '-' || siddetail_ori;		

	END IF;
	
	-- untuk retur jual -- cok
	IF (stipe_ori = 'RJ') THEN


		SELECT tbl_itemserialdt.origin_iddt 
		INTO siddetail_ori	
		FROM tbl_itemserialdt
		WHERE (tbl_itemserialdt.noserial = pnoserial) AND (tbl_itemserialdt.kodekantor = pkantor) AND
		(tbl_itemserialdt.kodeitem = pkodeitem) AND (tbl_itemserialdt.iddetail = siddetail);
  
	END IF;
	
	
	FOR recData IN (
		
		SELECT tbl_item_im.notransaksi,tbl_item_im.tanggal, tbl_item_im.hargadasar, 
			tbl_item_im.iddetail, tbl_item_im.satuandasar, tbl_item_im.sisa, 
			tbl_item_im.origin_iddt, tbl_item_im.origin_tipe, tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe
		FROM tbl_item_im
		WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.kodekantor = pkantor) AND (tbl_item_im.sisa > 0) 
		AND (tbl_item_im.iddetailtrs = siddetail_ori) 
		ORDER BY tbl_item_im.tanggal
		
	) LOOP

		icntdt = icntdt + 1;
		siddtpk = pnoserial || '-' || pidtrs || '-' || icntdt;
		dsisa = recData.sisa;

		EXIT WHEN done = 1;

		IF (dsisa >= djmldasar) THEN

			djmlupd = djmldasar;
			djmldasar = djmldasar - djmlupd;
			done = 1;

		ELSE

			djmlupd = dsisa;
			djmldasar = djmldasar - djmlupd;
			done = 0;

		END IF;

		
		INSERT INTO tbl_item_ik(IDDetailIM,NoTransaksi,KodeKantor, KodeItem, JumlahDasar, 
		HargaDasar,Tipe, SatuanDasar, iddetailserial, iddetailtrs,iddetail,tanggal, 
		origin_tipe, origin_iddt, ori_iddetail, ori_tipe)
		VALUES(recData.iddetail, pnotrs, pkantor, pkodeitem, djmlupd,
		dserialhp, ptipe, recData.satuandasar, pnoserial|| '-' ||pidtrs, pidtrs, siddtpk, ptanggal, 
		recData.origin_tipe, recData.origin_iddt, recData.ori_iddetail, recData.ori_tipe);			

		dtotalhpp = dtotalhpp + (recData.hargadasar * djmlupd);


		IF (ptransfer) = 0 THEN
		
			UPDATE tbl_item_im SET 
			keluar = keluar + djmlupd, 
			sisa = (masuk + rekeluar) - (keluar + transfer + remasuk + djmlupd)		
			WHERE iddetail = recData.iddetail;

			UPDATE tbl_item_im SET 
			keluar_konsi = keluar_konsi + djmlupd, 
			sisa_konsi = (masuk + rekeluar_konsi) - (keluar_konsi + remasuk + djmlupd)			
			WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;

		ELSEIF (ptransfer) = 1 THEN
	
			UPDATE tbl_item_im SET 
			transfer = transfer + djmlupd,		
			sisa = (masuk + rekeluar) - (keluar + transfer + remasuk + djmlupd)
			WHERE iddetail = recData.iddetail;

		END IF;
		

	END LOOP;

		

	RETURN dtotalhpp;

END;

$$;


ALTER FUNCTION public.hpp_ikserial(pidtrs character varying, pnotrs character varying, ptanggal timestamp without time zone, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, pnoserial character varying, pdesdigit integer, phpp numeric, ptransfer integer) OWNER TO sysi5adm;

--
-- Name: hpp_ikserial_del(character varying, character varying, character varying, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_ikserial_del(pidtrs character varying, pnotrs character varying, pkodeitem character varying, ptransfer integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  

  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
  djmllama  NUMERIC;
  djmlretur NUMERIC;
  djmlkotagih NUMERIC;
  
BEGIN

	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
	-- by ugi. 20.02.17 
	-- isi cek jmltagih
	-- by ugi 15.6.17
	-- pemisahan trs biasa dan konsi, perbaikan transfer

	SELECT COALESCE(SUM(COALESCE(tbl_item_ik.jmlretur, 0)),0) INTO djmlretur
	FROM tbl_item_ik
	WHERE (tbl_item_ik.iddetailserial = pidtrs);

	SELECT COALESCE(SUM(COALESCE(tbl_item_ik.jmlkotagih, 0)),0) INTO djmlkotagih
	FROM tbl_item_ik
	WHERE (tbl_item_ik.iddetailserial = pidtrs);

	
	IF (djmlretur) > 0 THEN
		RAISE 'Maaf Stok Item : % tidak dapat diubah karena telah terjadi retur. ' , pkodeitem;
	END IF;

	IF (djmlkotagih) > 0 THEN
		RAISE 'Maaf Stok Item : % tidak dapat diubah karena telah terjadi tagihan. ' , pkodeitem;
	END IF;

	

	FOR recData IN (

		SELECT iddetailim,kodeitem,jumlahdasar,iddetailtrs, origin_iddt, origin_tipe, 
		ori_iddetail, ori_tipe FROM tbl_item_ik
		WHERE (iddetailserial = pidtrs)

	) LOOP		

		IF (ptransfer) = 0 THEN	
			
			
			
			UPDATE tbl_item_im SET 
			keluar = keluar - recData.jumlahdasar, 
			sisa = (masuk + rekeluar) - (((keluar+transfer) - recData.jumlahdasar) + remasuk)
			WHERE iddetail = recData.iddetailim;
			
			-- update origin --
			UPDATE tbl_item_im SET 
			keluar_konsi = keluar_konsi - recData.jumlahdasar, 
			sisa_konsi = (masuk + rekeluar_konsi) - (((keluar_konsi) - recData.jumlahdasar) + remasuk) 	
			WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
			
			

		ELSEIF (ptransfer) = 1 THEN

			UPDATE tbl_item_im SET 
			transfer = transfer - recData.jumlahdasar,	
		  sisa = (masuk + rekeluar) - (((keluar+transfer) - recData.jumlahdasar) + remasuk)			
			WHERE iddetail = recData.iddetailim;

		END IF;
	

	END LOOP;
		
	DELETE FROM tbl_item_ik WHERE iddetailserial = pidtrs;

	-- 

	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_ikserial_del(pidtrs character varying, pnotrs character varying, pkodeitem character varying, ptransfer integer) OWNER TO sysi5adm;

--
-- Name: hpp_im(character varying, character varying, character varying, timestamp without time zone, character varying, character varying, numeric, character varying, numeric, character varying, numeric, integer, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pidetail_ori character varying, ptipe_ori character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
BEGIN


	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --

	siddetail = pidetail || '-trs';
	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	dhrgdasar = div_value(pharga, dkonversi, pdesdigit);
	sstdasar  = getitemsatuandasar(pkodeitem);
	
	--UPDATE tbl_imdt SET jmlmasuk=djmldasar,satuandsr=sstdasar,hargadsr=dhrgdasar,
	--		       jmlsisa=(djmldasar+jmlrkeluar)-jmlkeluar-jmlrmasuk
	--WHERE iddetail = pidetail;

IF (ptipe = 'KI') THEN

	INSERT INTO tbl_item_im
	(iddetail,iddetailtrs,notransaksi,kodekantor,tanggal,tipe,matauang,
	rate,kodeitem,jumlahdasar,satuandasar,hargadasar,masuk,
	keluar, sisa, sisa_konsi, flagavg,tgl_trs, ori_iddetail, ori_tipe)

	VALUES(siddetail, pidetail, pnotrs, pkantor, ptanggal, ptipe, pmu,
	prate, pkodeitem, djmldasar, sstdasar, dhrgdasar, djmldasar,
	0, djmldasar, djmldasar, 0, NOW(), siddetail, ptipe);  

ELSE

	INSERT INTO tbl_item_im
	(iddetail,iddetailtrs,notransaksi,kodekantor,tanggal,tipe,matauang,
	rate,kodeitem,jumlahdasar,satuandasar,hargadasar,masuk,
	keluar, sisa, flagavg,tgl_trs, ori_iddetail, ori_tipe)

	VALUES(siddetail, pidetail, pnotrs, pkantor, ptanggal, ptipe, pmu,
	prate, pkodeitem, djmldasar, sstdasar, dhrgdasar, djmldasar,
	0, djmldasar, 0, NOW(), pidetail_ori, ptipe_ori);  

END IF;
				
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pidetail_ori character varying, ptipe_ori character varying) OWNER TO sysi5adm;

--
-- Name: hpp_im_del(character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_del(pidetail character varying, pnotrs character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE   
  dmasuk NUMERIC;
  dkeluar NUMERIC;
	dtransfer NUMERIC;
  dremasuk NUMERIC; 
  drekeluar NUMERIC; 
  dsisa NUMERIC; 
BEGIN
	
	SELECT masuk , sisa, keluar, transfer, remasuk, rekeluar INTO dmasuk, dsisa, dkeluar, dtransfer, dremasuk, drekeluar
	FROM tbl_item_im
	WHERE (iddetailtrs = pidetail);

	IF ((djmldasar + drekeluar) - (dkeluar + dtransfer) - dremasuk) < 0 THEN
		RAISE 'Maaf Item : % tidak diubah atau dihapus, karena telah terjadi transaksi.' , pkodeitem;
	END IF;	
				
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_del(pidetail character varying, pnotrs character varying) OWNER TO sysi5adm;

--
-- Name: hpp_im_retur(character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_retur(pidtrs character varying, pnotrs character varying, pidtrsbeli character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  

	dkonversi NUMERIC;
	djmldasar NUMERIC;
	djmldasar2 NUMERIC;
	djmldasartemp NUMERIC;
	dhrgdasar NUMERIC; 
	siddetail VARCHAR;
	sstdasar  VARCHAR;
	--shppsys   VARCHAR;
	icntdt    INTEGER;
	siddtpk   VARCHAR;
	davghd    NUMERIC;
	done 	    INT DEFAULT 0;
	
	
	recData   RECORD;
	dsisa     NUMERIC; 
	djmlupd   NUMERIC;
	dsisastok NUMERIC;
	djmllama  NUMERIC;

	djmlkeluar  NUMERIC;
	djmlrekeluar  NUMERIC;
	djmlsisa  NUMERIC;

	snotrsim VARCHAR;
	djmlupdkonv NUMERIC;
	djmlkonvim NUMERIC;
	dtotalitemretur NUMERIC;

BEGIN

	-- 11.7.16 -- ck. update bug retur. retur lolos jika beda gudang, padahal gudang asal tidak sama.
	-- 13.7.2016 cok update tambahan jmlretur pada tbl_imdt dan tbl_imhd
	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --

	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	sstdasar  = getitemsatuandasar(pkodeitem);

	
	
	
	SELECT COALESCE(SUM(tbl_item_imret.jumlahdasar),0) INTO djmllama
	FROM tbl_item_imret
	INNER JOIN tbl_item_im ON (tbl_item_im.iddetail = tbl_item_imret.iddetailim)--modif by ugi
	WHERE tbl_item_imret.kodeitem = pkodeitem AND tbl_item_im.iddetailtrs = pidtrsbeli
	AND tbl_item_imret.iddetailtrs = pidtrs AND tbl_item_im.kodekantor = pkantor;
	-- kembali ditambah cok bug jika item retur -- 2.2.15

	SELECT COALESCE(SUM((tbl_item_im.jumlahdasar - tbl_item_im.keluar - tbl_item_im.remasuk - tbl_item_im.transfer)),0) INTO dsisastok
	FROM tbl_item_im
	WHERE tbl_item_im.kodeitem = pkodeitem AND tbl_item_im.iddetailtrs = pidtrsbeli AND tbl_item_im.kodekantor = pkantor;

	--SELECT COALESCE(SUM((tbl_item_im.jumlahdasar - tbl_item_im.keluar - tbl_item_im.remasuk - tbl_item_im.transfer) + tbl_item_im.rekeluar),0) INTO dsisastok
	--FROM tbl_item_im
	--WHERE tbl_item_im.kodeitem = pkodeitem AND tbl_item_im.iddetailtrs = pidtrsbeli AND tbl_item_im.kodekantor = pkantor;

	--RAISE 'kantor %, id %, disisa %, lama %, jmlkeluar % ' , pkantor, pidtrsbeli, dsisastok, djmllama, djmldasar ;


	IF ((dsisastok + djmllama ) - djmldasar) < 0 THEN    	
		RAISE 'Maaf Item : % tidak cukup untuk di retur. ' , pkodeitem;
	END IF;
	
	FOR recData IN (

		
		
		SELECT tbl_item_imret.iddetailim,tbl_item_imret.kodeitem,tbl_item_imret.jumlahdasar,tbl_item_imret.iddetailtrs, 
		tbl_item_im.iddetailtrs AS iddetailtrsim, tbl_item_imret.ori_iddetail, tbl_item_imret.ori_tipe 
		FROM tbl_item_im
		INNER JOIN tbl_item_imret ON (tbl_item_im.iddetail = tbl_item_imret.iddetailim)
		WHERE (tbl_item_imret.iddetailtrs = pidtrs)

	) LOOP		
		
		djmldasartemp = recData.jumlahdasar;
		
		--IF (ptipe = 'KI') THEN
		
			--UPDATE tbl_item_im SET 
			--remasuk = remasuk - recData.jumlahdasar,
			--sisa = (sisa + recData.jumlahdasar), 
			--sisa_konsi = (sisa_konsi + recData.jumlahdasar) 
			--WHERE iddetail = recData.iddetailim;

		--ELSE
		
			UPDATE tbl_item_im SET 
			remasuk = remasuk - recData.jumlahdasar,
			sisa = (sisa + recData.jumlahdasar)
			WHERE iddetail = recData.iddetailim;
			
			UPDATE tbl_item_im SET 
			remasuk_konsi = remasuk_konsi - recData.jumlahdasar,
			sisa_konsi = (sisa_konsi + recData.jumlahdasar) 
			WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
		
		--END IF;

		SELECT jmlkonversi INTO djmlkonvim
		FROM tbl_imdt 
		WHERE iddetail =  recData.iddetailtrsim;
		
		djmlupdkonv = div_value(djmldasartemp , djmlkonvim , pdesdigit);

		
		UPDATE tbl_imdt SET jmlretur = jmlretur - djmlupdkonv WHERE iddetail =  recData.iddetailtrsim;

	END LOOP;

	DELETE FROM tbl_item_imret WHERE iddetailtrs = pidtrs;

	icntdt = 0;
	
	FOR recData IN (

		SELECT tbl_item_im.iddetail, tbl_item_im.iddetailtrs, tbl_item_im.notransaksi, tbl_item_im.tanggal, 
		tbl_item_im.kodeitem, tbl_item_im.jumlahdasar, tbl_item_im.satuandasar,
		tbl_item_im.hargadasar, tbl_item_im.remasuk, (tbl_item_im.sisa) as sisabaru,
	  tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe	
		FROM tbl_item_im
		WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.iddetailtrs = pidtrsbeli) AND (tbl_item_im.sisa> 0)
		ORDER BY tbl_item_im.tanggal,tbl_item_im.iddetail
		

	) LOOP


		icntdt = icntdt + 1;
		siddtpk = pidtrs || '-' || icntdt;
		dsisa = recData.sisabaru ;
	
		EXIT WHEN done = 1;
	
		IF (dsisa >= djmldasar ) THEN

			djmlupd = djmldasar;
			djmldasar = djmldasar - djmlupd;
			done = 1;
		
		ELSE
			djmlupd = dsisa;
			djmldasar = djmldasar - djmlupd;
			done = 0;
		
		END IF;
		
		INSERT INTO tbl_item_imret(iddetail, iddetailim, iddetailtrs, 
		notransaksi, kodeitem, jumlahdasar, hargadasar, ori_iddetail, ori_tipe)
		VALUES(siddtpk, recData.iddetail, pidtrs, pnotrs, pkodeitem, djmlupd,
		recData.hargadasar, recData.ori_iddetail, recData.ori_tipe);			

		-- 13.7.16 --
		SELECT jmlkonversi INTO djmlkonvim
		FROM tbl_imdt 
		WHERE iddetail =  recData.iddetailtrs;
		
		djmlupdkonv = div_value(djmlupd , djmlkonvim , pdesdigit);
		UPDATE tbl_imdt SET jmlretur = jmlretur + djmlupdkonv WHERE iddetail =  recData.iddetailtrs;

--IF (ptipe = 'KI') THEN

--		UPDATE tbl_item_im SET 
--		remasuk = remasuk + djmlupd,
--		sisa = sisa - (djmlupd),
--		sisa_konsi = sisa_konsi - (djmlupd) 	
--		WHERE iddetail = recData.iddetail;
		
--ELSE
		
		UPDATE tbl_item_im SET 
		remasuk = remasuk + djmlupd,
		sisa = sisa - (djmlupd)
		WHERE iddetail = recData.iddetail;
		
  	UPDATE tbl_item_im SET 
		remasuk_konsi = remasuk_konsi + djmlupd,
		sisa_konsi = sisa_konsi - (djmlupd) 	
		WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
		
--END IF;

	END LOOP;

	-- 13.7.16 --
	SELECT notransaksi INTO snotrsim
	FROM tbl_imdt 
	WHERE iddetail =  pidtrsbeli;

	--16/07/2018 ubah kriteria iddetail jadi notransaksi--
	SELECT COALESCE(SUM(jmlretur),0) INTO dtotalitemretur
	FROM tbl_imdt 
	--WHERE iddetail =  pidtrsbeli;
	WHERE notransaksi =  snotrsim;

	UPDATE tbl_imhd SET totitemretur = dtotalitemretur WHERE notransaksi =  snotrsim;

	RETURN 0;

END;

$$;


ALTER FUNCTION public.hpp_im_retur(pidtrs character varying, pnotrs character varying, pidtrsbeli character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: hpp_im_retur_del(character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_retur_del(pidtrs character varying, pnotrs character varying, pidtrsbeli character varying, pkodeitem character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  shppsys   VARCHAR;
  icntdt    INTEGER;
  siddtpk   VARCHAR;
  davghd    NUMERIC;
  sserial   VARCHAR;
  
  done 	    INT DEFAULT 0;
  recData   RECORD;
  dsisa     NUMERIC; 
  djmlupd   NUMERIC;
  dsisastok NUMERIC;
  djmllama  NUMERIC;
  djmlkeluar  NUMERIC;
 djmlrekeluar  NUMERIC;
  djmlsisa  NUMERIC;

  snotrsim VARCHAR;
  djmlupdkonv NUMERIC;
  djmlkonvim NUMERIC;
  dtotalitemretur NUMERIC;
  
BEGIN

	-- 5.1.2016 cok update
	-- tambah idtrsserial pada tbl_item_imret untuk menghindari bug tidak tampil pada mutasi item --
	-- 11.7.2016 cok update bug dari id detail serial lagi. ok
	-- 13.7.2016 cok update tambahan jmlretur pada tbl_imdt dan tbl_imhd
	

	SELECT tbl_item.serial INTO sserial
	FROM tbl_item
	WHERE tbl_item.kodeitem = pkodeitem;
	
	IF (sserial = 'Y') THEN
		SELECT SUM(tbl_item_imret.jumlahdasar) INTO djmllama
		FROM tbl_item_imret
		WHERE tbl_item_imret.kodeitem = pkodeitem AND tbl_item_imret.idtrsserial = pidtrs;
	ELSE
		SELECT SUM(tbl_item_imret.jumlahdasar) INTO djmllama
		FROM tbl_item_imret
		WHERE tbl_item_imret.kodeitem = pkodeitem AND tbl_item_imret.iddetailtrs = pidtrs;
	END IF;

	SELECT SUM(tbl_item_im.keluar), SUM(tbl_item_im.jumlahdasar), SUM(tbl_item_im.rekeluar), SUM(tbl_item_im.sisa)
	INTO djmlkeluar, djmldasar, djmlrekeluar, djmlsisa
	FROM tbl_item_im
	WHERE tbl_item_im.kodeitem = pkodeitem AND 
	tbl_item_im.iddetailtrs = pidtrsbeli;
	
	

	IF (sserial = 'Y') THEN
		
		FOR recData IN (

		SELECT iddetailim,kodeitem,jumlahdasar,iddetailtrs, ori_iddetail, ori_tipe  FROM tbl_item_imret
		WHERE (idtrsserial = pidtrs) --<beda idtrsserial

		) LOOP		
			
			SELECT jmlkonversi INTO djmlkonvim
			FROM tbl_imdt 
			WHERE iddetail =  pidtrsbeli;
					
			djmlupdkonv = div_value(recData.jumlahdasar , djmlkonvim , 3);			
			UPDATE tbl_imdt SET jmlretur = jmlretur - djmlupdkonv WHERE iddetail =  pidtrsbeli;
			
			--UPDATE tbl_item_im SET 
			--remasuk = remasuk - recData.jumlahdasar,
			--sisa = (sisa + recData.jumlahdasar),
			--sisa_konsi = (sisa_konsi + recData.jumlahdasar)
			--WHERE iddetail = recData.iddetailim;
			
			
			UPDATE tbl_item_im SET 
			remasuk = remasuk - recData.jumlahdasar,
			sisa = (sisa + recData.jumlahdasar)
			WHERE iddetail = recData.iddetailim;
			
			UPDATE tbl_item_im SET 
			remasuk_konsi = remasuk_konsi - recData.jumlahdasar,
			sisa_konsi = (sisa_konsi + recData.jumlahdasar) 
			WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
			
			

		END LOOP;
		
		DELETE FROM tbl_item_imret WHERE idtrsserial = pidtrs;

	ELSE
		FOR recData IN (

		SELECT iddetailim,kodeitem,jumlahdasar,iddetailtrs, ori_iddetail, ori_tipe FROM tbl_item_imret
		WHERE (iddetailtrs = pidtrs) --<beda iddetailtrs

		) LOOP		
			

			SELECT jmlkonversi INTO djmlkonvim
			FROM tbl_imdt 
			WHERE iddetail =  pidtrsbeli;
					
			djmlupdkonv = div_value(recData.jumlahdasar , djmlkonvim , 3);			
			UPDATE tbl_imdt SET jmlretur = jmlretur - djmlupdkonv WHERE iddetail =  pidtrsbeli;
	
			
			--UPDATE tbl_item_im SET 
			--remasuk = remasuk - recData.jumlahdasar,
			--sisa = (sisa + recData.jumlahdasar),
			--sisa_konsi = (sisa_konsi + recData.jumlahdasar)
			--WHERE iddetail = recData.iddetailim;
			
			UPDATE tbl_item_im SET 
			remasuk = remasuk - recData.jumlahdasar,
			sisa = (sisa + recData.jumlahdasar)
			WHERE iddetail = recData.iddetailim;
			
			UPDATE tbl_item_im SET 
			remasuk_konsi = remasuk_konsi - recData.jumlahdasar,
			sisa_konsi = (sisa_konsi + recData.jumlahdasar) 
			WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
		

		END LOOP;

		DELETE FROM tbl_item_imret WHERE iddetailtrs = pidtrs;

	END IF;
	
	
		
	SELECT notransaksi INTO snotrsim
	FROM tbl_imdt 
	WHERE iddetail = pidtrsbeli;

	--16/07/2018 ubah kriteria iddetail jadi notransaksi--
	SELECT COALESCE(SUM(jmlretur),0) INTO dtotalitemretur
	FROM tbl_imdt 
	--WHERE iddetail =  pidtrsbeli;
	WHERE notransaksi =  snotrsim;

	UPDATE tbl_imhd SET totitemretur = dtotalitemretur WHERE notransaksi =  snotrsim;

	DELETE FROM TBL_REF_RETUR WHERE iddetail = pidtrs;
		
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_retur_del(pidtrs character varying, pnotrs character varying, pidtrsbeli character varying, pkodeitem character varying) OWNER TO sysi5adm;

--
-- Name: hpp_im_retur_v3(character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, integer, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_retur_v3(pidtrs character varying, pnotrs character varying, pidtrsbeli character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer, pkonversi numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  

	dkonversi NUMERIC;
	djmldasar NUMERIC;
	djmldasar2 NUMERIC;
	djmldasartemp NUMERIC;
	dhrgdasar NUMERIC; 
	siddetail VARCHAR;
	--sstdasar  VARCHAR;
	--shppsys   VARCHAR;
	icntdt    INTEGER;
	siddtpk   VARCHAR;
	davghd    NUMERIC;
	done 	    INT DEFAULT 0;
	
	
	recData   RECORD;
	dsisa     NUMERIC; 
	djmlupd   NUMERIC;
	dsisastok NUMERIC;
	djmllama  NUMERIC;

	djmlkeluar  NUMERIC;
	djmlrekeluar  NUMERIC;
	djmlsisa  NUMERIC;

	snotrsim VARCHAR;
	djmlupdkonv NUMERIC;
	djmlkonvim NUMERIC;
	dtotalitemretur NUMERIC;

BEGIN

	-- 11.7.16 -- ck. update bug retur. retur lolos jika beda gudang, padahal gudang asal tidak sama.
	-- 13.7.2016 cok update tambahan jmlretur pada tbl_imdt dan tbl_imhd
	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --
	

	-- dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = pkonversi * pjumlah;
	djmldasar = ROUND(djmldasar, 3); -- FIX 28.08.19
	-- sstdasar  = getitemsatuandasar(pkodeitem);
	
	
	SELECT COALESCE(SUM(tbl_item_imret.jumlahdasar),0) INTO djmllama
	FROM tbl_item_imret
	INNER JOIN tbl_item_im ON (tbl_item_im.iddetail = tbl_item_imret.iddetailim) -- modif by ugi
	WHERE tbl_item_imret.kodeitem = pkodeitem AND tbl_item_im.iddetailtrs = pidtrsbeli
	AND tbl_item_imret.iddetailtrs = pidtrs AND tbl_item_im.kodekantor = pkantor;
	-- kembali ditambah cok bug jika item retur -- 2.2.15

	SELECT COALESCE(SUM((tbl_item_im.jumlahdasar - tbl_item_im.keluar - tbl_item_im.remasuk - tbl_item_im.transfer)),0) INTO dsisastok
	FROM tbl_item_im
	WHERE tbl_item_im.kodeitem = pkodeitem AND tbl_item_im.iddetailtrs = pidtrsbeli AND tbl_item_im.kodekantor = pkantor;

	--SELECT COALESCE(SUM((tbl_item_im.jumlahdasar - tbl_item_im.keluar - tbl_item_im.remasuk - tbl_item_im.transfer) + tbl_item_im.rekeluar),0) INTO dsisastok
	--FROM tbl_item_im
	--WHERE tbl_item_im.kodeitem = pkodeitem AND tbl_item_im.iddetailtrs = pidtrsbeli AND tbl_item_im.kodekantor = pkantor;

	--RAISE 'kantor %, id %, disisa %, lama %, jmlkeluar % ' , pkantor, pidtrsbeli, dsisastok, djmllama, djmldasar ;


	IF ((dsisastok + djmllama ) - djmldasar) < 0 THEN    	
		RAISE 'Maaf Item : % tidak cukup untuk di retur. ' , pkodeitem;
	END IF;
	
	FOR recData IN (

		
		
		SELECT tbl_item_imret.iddetailim,tbl_item_imret.kodeitem,tbl_item_imret.jumlahdasar,tbl_item_imret.iddetailtrs, 
		tbl_item_im.iddetailtrs AS iddetailtrsim, tbl_item_imret.ori_iddetail, tbl_item_imret.ori_tipe 
		FROM tbl_item_im
		INNER JOIN tbl_item_imret ON (tbl_item_im.iddetail = tbl_item_imret.iddetailim)
		WHERE (tbl_item_imret.iddetailtrs = pidtrs)

	) LOOP		
		
		djmldasartemp = recData.jumlahdasar;
		
		--IF (ptipe = 'KI') THEN
		
			--UPDATE tbl_item_im SET 
			--remasuk = remasuk - recData.jumlahdasar,
			--sisa = (sisa + recData.jumlahdasar), 
			--sisa_konsi = (sisa_konsi + recData.jumlahdasar) 
			--WHERE iddetail = recData.iddetailim;

		--ELSE
		
			UPDATE tbl_item_im SET 
			remasuk = remasuk - recData.jumlahdasar,
			sisa = (sisa + recData.jumlahdasar)
			WHERE iddetail = recData.iddetailim;
			
			UPDATE tbl_item_im SET 
			remasuk_konsi = remasuk_konsi - recData.jumlahdasar,
			sisa_konsi = (sisa_konsi + recData.jumlahdasar) 
			WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
		
		--END IF;

		SELECT jmlkonversi INTO djmlkonvim
		FROM tbl_imdt 
		WHERE iddetail =  recData.iddetailtrsim;
		
		djmlupdkonv = div_value(djmldasartemp , djmlkonvim , pdesdigit);

		
		UPDATE tbl_imdt SET jmlretur = jmlretur - djmlupdkonv WHERE iddetail =  recData.iddetailtrsim;

	END LOOP;

	DELETE FROM tbl_item_imret WHERE iddetailtrs = pidtrs;

	icntdt = 0;
	
	FOR recData IN (

		SELECT tbl_item_im.iddetail, tbl_item_im.iddetailtrs, tbl_item_im.notransaksi, tbl_item_im.tanggal, 
		tbl_item_im.kodeitem, tbl_item_im.jumlahdasar, tbl_item_im.satuandasar,
		tbl_item_im.hargadasar, tbl_item_im.remasuk, (tbl_item_im.sisa) as sisabaru,
	  tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe	
		FROM tbl_item_im
		WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.iddetailtrs = pidtrsbeli) AND (tbl_item_im.sisa> 0)
		ORDER BY tbl_item_im.tanggal,tbl_item_im.iddetail
		

	) LOOP


		icntdt = icntdt + 1;
		siddtpk = pidtrs || '-' || icntdt;
		dsisa = recData.sisabaru ;
	
		EXIT WHEN done = 1;
	
		IF (dsisa >= djmldasar ) THEN

			djmlupd = djmldasar;
			djmldasar = djmldasar - djmlupd;
			done = 1;
		
		ELSE
			djmlupd = dsisa;
			djmldasar = djmldasar - djmlupd;
			done = 0;
		
		END IF;
		
		INSERT INTO tbl_item_imret(iddetail, iddetailim, iddetailtrs, 
		notransaksi, kodeitem, jumlahdasar, hargadasar, ori_iddetail, ori_tipe)
		VALUES(siddtpk, recData.iddetail, pidtrs, pnotrs, pkodeitem, djmlupd,
		recData.hargadasar, recData.ori_iddetail, recData.ori_tipe);			

		-- 13.7.16 --
		SELECT jmlkonversi INTO djmlkonvim
		FROM tbl_imdt 
		WHERE iddetail =  recData.iddetailtrs;
		
		djmlupdkonv = div_value(djmlupd , djmlkonvim , pdesdigit);
		UPDATE tbl_imdt SET jmlretur = jmlretur + djmlupdkonv WHERE iddetail =  recData.iddetailtrs;

--IF (ptipe = 'KI') THEN

--		UPDATE tbl_item_im SET 
--		remasuk = remasuk + djmlupd,
--		sisa = sisa - (djmlupd),
--		sisa_konsi = sisa_konsi - (djmlupd) 	
--		WHERE iddetail = recData.iddetail;
		
--ELSE
		
		UPDATE tbl_item_im SET 
		remasuk = remasuk + djmlupd,
		sisa = sisa - (djmlupd)
		WHERE iddetail = recData.iddetail;
		
  	UPDATE tbl_item_im SET 
		remasuk_konsi = remasuk_konsi + djmlupd,
		sisa_konsi = sisa_konsi - (djmlupd) 	
		WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
		
--END IF;

	END LOOP;

	-- 13.7.16 --
	SELECT notransaksi INTO snotrsim
	FROM tbl_imdt 
	WHERE iddetail =  pidtrsbeli;

	--16/07/2018 ubah kriteria iddetail jadi notransaksi--
	SELECT COALESCE(SUM(jmlretur),0) INTO dtotalitemretur
	FROM tbl_imdt 
	--WHERE iddetail =  pidtrsbeli;
	WHERE notransaksi =  snotrsim;

	UPDATE tbl_imhd SET totitemretur = dtotalitemretur WHERE notransaksi =  snotrsim;

	--19/08/2019 table ref retur untuk membantu saat aks
	
	DELETE FROM TBL_REF_RETUR WHERE iddetail = pidtrs;

	INSERT INTO TBL_REF_RETUR (iddetail, notransaksi, iddetailim, kodeitem, rate, jumlah)
	VALUES (pidtrs, pnotrs,  pidtrsbeli,  pkodeitem, 1 , (pkonversi * pjumlah)) ;
		
	RETURN 0;

END;

$$;


ALTER FUNCTION public.hpp_im_retur_v3(pidtrs character varying, pnotrs character varying, pidtrsbeli character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, psatuan character varying, pdesdigit integer, pkonversi numeric) OWNER TO sysi5adm;

--
-- Name: hpp_im_returserial(character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, integer, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_returserial(pidtrs character varying, pnotrs character varying, pidtrsbeli character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, pnoserial character varying, pdesdigit integer, phpp numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
	dkonversi NUMERIC;
	djmldasar NUMERIC;
	djmldasar2 NUMERIC;
	djmldasartemp NUMERIC;
	dhrgdasar NUMERIC; 
	siddetail VARCHAR;
	sstdasar  VARCHAR;
	shppsys   VARCHAR;
	icntdt    INTEGER;
	siddtpk   VARCHAR;
	davghd    NUMERIC;

	done 	  INT DEFAULT 0;
	recData   RECORD;
	dsisa     NUMERIC; 
	djmlupd   NUMERIC;
	dsisastok NUMERIC;
	djmllama  NUMERIC;
	djmlkeluar  NUMERIC;
	djmlrekeluar  NUMERIC;
	djmlsisa  NUMERIC;

	snotrsim VARCHAR;
	djmlupdkonv NUMERIC;
	djmlkonvim NUMERIC;
	dtotalitemretur NUMERIC;
  
BEGIN

	-- 5-1-2016 by cok 
	-- bug : tidak tampil pada mutasi item, tambah field 'idtrsserial'
	-- 11.7.16 -- ck. update bug retur. retur lolos jika beda gudang, padahal gudang asal tidak sama.
	-- 13.7.2016 cok update tambahan jmlretur pada tbl_imdt dan tbl_imhd

	djmldasar = pjumlah;
	sstdasar  = getitemsatuandasar(pkodeitem);

	SELECT COALESCE(SUM(tbl_item_imret.jumlahdasar),0) INTO djmllama
	FROM tbl_item_imret
	INNER JOIN tbl_item_im ON (tbl_item_im.iddetail = tbl_item_imret.iddetailim)--modif by ugi
	WHERE tbl_item_imret.kodeitem = pkodeitem AND tbl_item_im.iddetailtrs = pidtrsbeli 
	AND tbl_item_im.kodekantor = pkantor;
	-- AND (tbl_item_im.hargadasar = phpp); --tbl_item_imret.iddetailtrs = pidtrs;

	SELECT COALESCE(SUM((tbl_item_im.jumlahdasar - tbl_item_im.keluar - tbl_item_im.remasuk) + tbl_item_im.rekeluar),0) INTO dsisastok
	FROM tbl_item_im
	WHERE tbl_item_im.kodeitem = pkodeitem AND tbl_item_im.iddetailtrs = pidtrsbeli AND tbl_item_im.kodekantor = pkantor;
	--AND (tbl_item_im.hargadasar = phpp);
	
	IF ((dsisastok + djmllama ) - djmldasar) < 0 THEN
		RAISE 'Maaf Item : % tidak cukup untuk di retur. ' , pkodeitem;
	END IF;	
	
	FOR recData IN (

		SELECT tbl_item_imret.iddetailim, tbl_item_imret.kodeitem, tbl_item_imret.jumlahdasar, tbl_item_imret.iddetailtrs,
		tbl_item_im.iddetailtrs AS iddetailtrsim, tbl_item_imret.ori_iddetail, tbl_item_imret.ori_tipe
		FROM tbl_item_im
		INNER JOIN tbl_item_imret ON (tbl_item_im.iddetail = tbl_item_imret.iddetailim)

		WHERE (idtrsserial = pnoserial || '-' || pidtrs)
		

	) LOOP		
	
				
		UPDATE tbl_item_im SET 
		remasuk = remasuk - recData.jumlahdasar,
		sisa = (sisa + recData.jumlahdasar)
		WHERE iddetail = recData.iddetailim;
		
		UPDATE tbl_item_im SET 
		remasuk_konsi = remasuk_konsi - recData.jumlahdasar,
		sisa_konsi = (sisa_konsi + recData.jumlahdasar) 
		WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
			

		SELECT jmlkonversi INTO djmlkonvim
		FROM tbl_imdt 
		WHERE iddetail =  recData.iddetailtrsim;
		
		djmlupdkonv = div_value(djmldasartemp , djmlkonvim , pdesdigit);
		UPDATE tbl_imdt SET jmlretur = jmlretur - djmlupdkonv WHERE iddetail =  recData.iddetailtrsim;
	

	END LOOP;
	
		
	--DELETE FROM tbl_item_imret WHERE iddetailtrs = pnoserial || '-' || pidtrs;
	DELETE FROM tbl_item_imret WHERE idtrsserial = pnoserial || '-' || pidtrs;
	
	-- 
	icntdt = 0;
		
		
	FOR recData IN (

		SELECT tbl_item_im.iddetail, tbl_item_im.iddetailtrs, tbl_item_im.notransaksi, tbl_item_im.tanggal, 
		tbl_item_im.kodeitem, tbl_item_im.jumlahdasar, tbl_item_im.satuandasar,
		tbl_item_im.hargadasar, tbl_item_im.remasuk, (tbl_item_im.sisa) as sisabaru,
		tbl_item_im.ori_iddetail, tbl_item_im.ori_tipe	
		FROM tbl_item_im
		WHERE (tbl_item_im.kodeitem = pkodeitem) AND (tbl_item_im.iddetailtrs = pidtrsbeli) AND (tbl_item_im.sisa > 0) 
		--AND (tbl_item_im.hargadasar = phpp)
		ORDER BY tbl_item_im.tanggal,tbl_item_im.iddetail
				
	) LOOP

		icntdt = icntdt + 1;
		siddtpk = pnoserial || '-' || pidtrs || '-' || icntdt;
		
		dsisa = recData.sisabaru ;
		
		EXIT WHEN done = 1;
		
		IF (dsisa >= djmldasar ) THEN
		
			djmlupd = djmldasar;
			djmldasar = djmldasar - djmlupd;
			done = 1;
			
		ELSE

			djmlupd = dsisa;
			djmldasar = djmldasar - djmlupd;
			done = 0;
			
		END IF;
			
		INSERT INTO tbl_item_imret(iddetail, iddetailim, iddetailtrs, 
		notransaksi, kodeitem, jumlahdasar, hargadasar, idtrsserial, ori_iddetail, ori_tipe )
		VALUES(siddtpk, recData.iddetail, pidtrs, pnotrs, pkodeitem, djmlupd,
		recData.hargadasar, pnoserial || '-' || pidtrs, recData.ori_iddetail, recData.ori_tipe);			
		
		-- 13.7.16 --
		SELECT jmlkonversi INTO djmlkonvim
		FROM tbl_imdt 
		WHERE iddetail =  recData.iddetailtrs;
		
		djmlupdkonv = div_value(djmlupd , djmlkonvim , pdesdigit);
		UPDATE tbl_imdt SET jmlretur = jmlretur + djmlupdkonv WHERE iddetail =  recData.iddetailtrs;


		UPDATE tbl_item_im SET 
		remasuk = remasuk + djmlupd,
		sisa = sisa - (djmlupd)
		WHERE iddetail = recData.iddetail;
		
  	UPDATE tbl_item_im SET 
		remasuk_konsi = remasuk_konsi + djmlupd,
		sisa_konsi = sisa_konsi - (djmlupd) 	
		WHERE iddetail = recData.ori_iddetail AND tipe = recData.ori_tipe;
		

	END LOOP;

	-- 13.7.16 --
	SELECT notransaksi INTO snotrsim
	FROM tbl_imdt 
	WHERE iddetail =  pidtrsbeli;

	SELECT COALESCE(SUM(jmlretur),0) INTO dtotalitemretur
	FROM tbl_imdt 
	WHERE iddetail =  pidtrsbeli;

	UPDATE tbl_imhd SET totitemretur = dtotalitemretur WHERE notransaksi =  snotrsim;
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_returserial(pidtrs character varying, pnotrs character varying, pidtrsbeli character varying, pkantor character varying, ptipe character varying, pkodeitem character varying, pjumlah numeric, pnoserial character varying, pdesdigit integer, phpp numeric) OWNER TO sysi5adm;

--
-- Name: hpp_im_serialtambah(character varying, character varying, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_serialtambah(pidetail character varying, pnotrs character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  dharga_im NUMERIC; 
  dpot_im NUMERIC; 
  dpjk_im NUMERIC; 
  djml_im NUMERIC; 
  satuan_im VARCHAR;
  spajakhpp VARCHAR;
  dxtax  NUMERIC; 

BEGIN

	-- modul ini untuk simpan no serial berserta harga item saat pembelian --
	-- 23.06.15 --

	-- 25.06.2017 -- penambahan source_id pada serial detail
	
	IF (ptipe = 'SA') THEN		
		-- cek data saldo awal --
		SELECT tbl_item_sa.harga, 0 as potongan, 0 as pajak, tbl_item_sa.satuan, tbl_item_sa.jumlah
		INTO dharga_im, dpot_im, dpjk_im, satuan_im, djml_im
		FROM tbl_item_sa 
		WHERE tbl_item_sa.iddetailtrs = pidetail AND tbl_item_sa.notransaksi = pnotrs;
	
	ELSE	
		-- cek data pembelian --
		SELECT tbl_imdt.harga, tbl_imdt.potongan, tbl_imdt.pajak, tbl_imdt.satuan, tbl_imdt.jumlah
		INTO dharga_im, dpot_im, dpjk_im, satuan_im, djml_im
		FROM tbl_imdt 
		WHERE tbl_imdt.iddetail = pidetail AND tbl_imdt.notransaksi = pnotrs;
	END IF;

	-- cek konfigurasi sistem --
	SELECT confvalue INTO spajakhpp
	FROM tbl_conf 
	WHERE confname = 'PJKPPN_TO_HPP';

	dharga_im = dharga_im - (dharga_im * (dpot_im/100));

	IF (spajakhpp = '1') THEN

		dxtax = 100 + dpjk_im;
		dharga_im = ((100/dxtax) * dharga_im );
				
	END IF;
			
	dkonversi = getjumlahsatuan(pkodeitem, satuan_im);
	djmldasar = dkonversi * djml_im;
	dhrgdasar = div_value(dharga_im, dkonversi, 3);
	sstdasar  = getitemsatuandasar(pkodeitem);

	--RAISE 'HARGA DASAR = %, %' , dhrgdasar, pidetail ;

	INSERT INTO tbl_itemserial(noserial, kodeitem, dateupd, kodekantor, tipe, notransaksi, iddetail, harga, origin_iddt, origin_tipe)
	VALUES(pnoserial, pkodeitem, now(), pkantor, ptipe, pnotrs, pidetail, dhrgdasar, pidetail, ptipe);

	INSERT INTO tbl_itemserialdt(noserial, tipe, notransaksi, iddetail, kodeitem, kodekantor, dateupd, harga, origin_iddt, origin_tipe)
	VALUES (pnoserial, ptipe,  pnotrs, pidetail, pkodeitem, pkantor, now(), dhrgdasar, pidetail, ptipe);
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_serialtambah(pidetail character varying, pnotrs character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying) OWNER TO sysi5adm;

--
-- Name: hpp_im_serialtambah_op(character varying, character varying, character varying, character varying, character varying, character varying, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_serialtambah_op(pidetail character varying, pnotrs character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying, hargadasar numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  dharga_im NUMERIC; 
  dpot_im NUMERIC; 
  dpjk_im NUMERIC; 
  djml_im NUMERIC; 
  satuan_im VARCHAR;
  spajakhpp VARCHAR;
  dxtax  NUMERIC; 

BEGIN

	-- modul ini untuk simpan no serial pada opname stok --
	-- 23.02.16 --

	-- 25.6.17 penambahan source id
		
	dhrgdasar  = hargadasar;

	--RAISE 'HARGA DASAR = %, %' , dhrgdasar, pidetail ;

	INSERT INTO tbl_itemserial(noserial, kodeitem, dateupd, kodekantor, tipe, notransaksi, iddetail, harga, origin_iddt, origin_tipe)
	VALUES(pnoserial, pkodeitem, now(), pkantor, ptipe, pnotrs, pidetail, dhrgdasar, pidetail, ptipe);

	INSERT INTO tbl_itemserialdt(noserial, tipe, notransaksi, iddetail, kodeitem, kodekantor, dateupd, harga, origin_iddt, origin_tipe)
	VALUES (pnoserial, ptipe,  pnotrs, pidetail, pkodeitem, pkantor, now(), dhrgdasar, pidetail, ptipe);
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_serialtambah_op(pidetail character varying, pnotrs character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying, hargadasar numeric) OWNER TO sysi5adm;

--
-- Name: hpp_im_serialtambah_rjflex(character varying, character varying, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_serialtambah_rjflex(pidetail character varying, pnotrs character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  dharga_im NUMERIC; 
  dpot_im NUMERIC; 
  dpjk_im NUMERIC; 
  djml_im NUMERIC; 
  satuan_im VARCHAR;
  spajakhpp VARCHAR;
  dxtax  NUMERIC; 

BEGIN

	-- modul ini untuk simpan no serial berserta harga item saat pembelian --
	-- 23.06.15 --

	-- 25.06.2017 -- penambahan source_id pada serial detail
	-- cek data pembelian --

	SELECT tbl_ikdt.harga, tbl_ikdt.potongan, tbl_ikdt.pajak, tbl_ikdt.satuan, tbl_ikdt.jumlah
	INTO dharga_im, dpot_im, dpjk_im, satuan_im, djml_im
	FROM tbl_ikdt 
	WHERE tbl_ikdt.iddetail = pidetail AND tbl_ikdt.notransaksi = pnotrs;
	
	-- cek konfigurasi sistem --
	SELECT confvalue INTO spajakhpp
	FROM tbl_conf 
	WHERE confname = 'PJKPPN_TO_HPP';

	dharga_im = getlastupdhp(pkodeitem);
	dharga_im = dharga_im - (dharga_im * (dpot_im/100));

	IF (spajakhpp = '1') THEN

		dxtax = 100 + dpjk_im;
		dharga_im = ((100/dxtax) * dharga_im );
				
	END IF;
			
	dkonversi = getjumlahsatuan(pkodeitem, satuan_im);
	djmldasar = dkonversi * djml_im;
	dhrgdasar = div_value(dharga_im, dkonversi, 3);
	sstdasar  = getitemsatuandasar(pkodeitem);

	--RAISE 'HARGA DASAR = %, %' , dhrgdasar, pidetail ;

	INSERT INTO tbl_itemserial(noserial, kodeitem, dateupd, kodekantor, tipe, notransaksi, iddetail, harga, origin_iddt, origin_tipe)
	VALUES(pnoserial, pkodeitem, now(), pkantor, ptipe, pnotrs, pidetail, dhrgdasar, pidetail, ptipe);

	INSERT INTO tbl_itemserialdt(noserial, tipe, notransaksi, iddetail, kodeitem, kodekantor, dateupd, harga, origin_iddt, origin_tipe)
	VALUES (pnoserial, ptipe,  pnotrs, pidetail, pkodeitem, pkantor, now(), dhrgdasar, pidetail, ptipe);
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_serialtambah_rjflex(pidetail character varying, pnotrs character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying) OWNER TO sysi5adm;

--
-- Name: hpp_im_serialtambah_rjflex_v3(character varying, character varying, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_serialtambah_rjflex_v3(pidetail character varying, pnotrs character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  dharga_im NUMERIC; 
  dpot_im NUMERIC; 
  dpjk_im NUMERIC; 
  djml_im NUMERIC; 
  djml_im_konv NUMERIC; 
  satuan_im VARCHAR;
  spajakhpp VARCHAR;
  dxtax  NUMERIC; 

BEGIN

	-- modul ini untuk simpan no serial berserta harga item saat pembelian --
	-- 23.06.15 --

	-- 25.06.2017 -- penambahan source_id pada serial detail
	-- cek data pembelian --

	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --

	SELECT tbl_ikdt.harga, tbl_ikdt.potongan, tbl_ikdt.pajak, tbl_ikdt.satuan, tbl_ikdt.jumlah, tbl_ikdt.jmlkonversi
	INTO dharga_im, dpot_im, dpjk_im, satuan_im, djml_im, djml_im_konv
	FROM tbl_ikdt 
	WHERE tbl_ikdt.iddetail = pidetail AND tbl_ikdt.notransaksi = pnotrs;
	
	-- cek konfigurasi sistem --
	SELECT confvalue INTO spajakhpp
	FROM tbl_conf 
	WHERE confname = 'PJKPPN_TO_HPP';

	dharga_im = getlastupdhp(pkodeitem); -- ambil harga pokok di master --
	dharga_im = dharga_im - (dharga_im * (dpot_im/100));

	IF (spajakhpp = '1') THEN

		dxtax = 100 + dpjk_im;
		dharga_im = ((100/dxtax) * dharga_im );
				
	END IF;
			
	-- dkonversi = getjumlahsatuan(pkodeitem, satuan_im);
	djmldasar = djml_im_konv * djml_im;
	dhrgdasar = div_value(dharga_im, djml_im_konv, 3);
	-- sstdasar  = getitemsatuandasar(pkodeitem);

	-- RAISE 'HARGA DASAR = %, %' , dhrgdasar, pidetail ;

	INSERT INTO tbl_itemserial(noserial, kodeitem, dateupd, kodekantor, tipe, notransaksi, iddetail, harga, origin_iddt, origin_tipe)
	VALUES(pnoserial, pkodeitem, now(), pkantor, ptipe, pnotrs, pidetail, dhrgdasar, pidetail, ptipe);

	INSERT INTO tbl_itemserialdt(noserial, tipe, notransaksi, iddetail, kodeitem, kodekantor, dateupd, harga, origin_iddt, origin_tipe)
	VALUES (pnoserial, ptipe,  pnotrs, pidetail, pkodeitem, pkantor, now(), dhrgdasar, pidetail, ptipe);
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_serialtambah_rjflex_v3(pidetail character varying, pnotrs character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying) OWNER TO sysi5adm;

--
-- Name: hpp_im_serialtambah_v3(character varying, character varying, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_serialtambah_v3(pidetail character varying, pnotrs character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  dharga_im NUMERIC; 
  dpot_im NUMERIC; 
  dpot_im2 NUMERIC; 
  dpot_im3 NUMERIC; 
  dpot_im4 NUMERIC; 
  dpjk_im NUMERIC; 
  djml_im NUMERIC; 
  djml_im_konv NUMERIC; 
  satuan_im VARCHAR;
  spajakhpp VARCHAR;
  dxtax  NUMERIC; 

BEGIN

	-- modul ini untuk simpan no serial berserta harga item saat pembelian --
	-- 23.06.15 --

	-- 25.06.2017 -- penambahan source_id pada serial detail
	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --
	
	IF (ptipe = 'SA') THEN		
		-- cek data saldo awal --
		SELECT tbl_item_sa.harga, 0 as potongan, 0 as pajak, tbl_item_sa.satuan, tbl_item_sa.jumlah, tbl_item_sa.jmlkonversi
		INTO dharga_im, dpot_im, dpjk_im, satuan_im, djml_im, djml_im_konv
		FROM tbl_item_sa 
		WHERE tbl_item_sa.iddetailtrs = pidetail AND tbl_item_sa.notransaksi = pnotrs;
	
	ELSE	
		-- cek data pembelian --
		SELECT tbl_imdt.harga, tbl_imdt.potongan, tbl_imdt.potongan2, tbl_imdt.potongan3, tbl_imdt.potongan4, tbl_imdt.pajak, tbl_imdt.satuan, tbl_imdt.jumlah, tbl_imdt.jmlkonversi
		INTO dharga_im, dpot_im, dpot_im2, dpot_im3, dpot_im4, dpjk_im, satuan_im, djml_im, djml_im_konv
		FROM tbl_imdt 
		WHERE tbl_imdt.iddetail = pidetail AND tbl_imdt.notransaksi = pnotrs;
	END IF;

	-- cek konfigurasi sistem --
	SELECT confvalue INTO spajakhpp
	FROM tbl_conf 
	WHERE confname = 'PJKPPN_TO_HPP';

	dharga_im = dharga_im - (dharga_im * (dpot_im/100));

	IF (dpot_im2 > 0) THEN
		dharga_im = dharga_im - (dharga_im * (dpot_im2/100));
	END IF;

	IF (dpot_im3 > 0) THEN
		dharga_im = dharga_im - (dharga_im * (dpot_im3/100));
	END IF;

	IF (dpot_im4 > 0) THEN
		dharga_im = dharga_im - (dharga_im * (dpot_im4/100));
	END IF;

	IF (spajakhpp = '1') THEN

		dxtax = 100 + dpjk_im;
		dharga_im = ((100/dxtax) * dharga_im );
				
	END IF;
			
	-- dkonversi = getjumlahsatuan(pkodeitem, satuan_im);
	djmldasar = djml_im_konv * djml_im;
	dhrgdasar = ROUND(div_value(dharga_im, djml_im_konv, 3), 3);
	-- sstdasar  = getitemsatuandasar(pkodeitem);

	--RAISE 'HARGA DASAR = %, %' , dhrgdasar, pidetail ;

	INSERT INTO tbl_itemserial(noserial, kodeitem, dateupd, kodekantor, tipe, notransaksi, iddetail, harga, origin_iddt, origin_tipe)
	VALUES(pnoserial, pkodeitem, now(), pkantor, ptipe, pnotrs, pidetail, dhrgdasar, pidetail, ptipe);

	INSERT INTO tbl_itemserialdt(noserial, tipe, notransaksi, iddetail, kodeitem, kodekantor, dateupd, harga, origin_iddt, origin_tipe)
	VALUES (pnoserial, ptipe,  pnotrs, pidetail, pkodeitem, pkantor, now(), dhrgdasar, pidetail, ptipe);
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_serialtambah_v3(pidetail character varying, pnotrs character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying) OWNER TO sysi5adm;

--
-- Name: hpp_im_serialupdate(character varying, character varying, character varying, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_serialupdate(pidetail character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying, pnotrs_old character varying, pnotrs_new character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  dharga_im NUMERIC; 
  dpot_im NUMERIC; 
  dpjk_im NUMERIC; 
  djml_im NUMERIC; 
  satuan_im VARCHAR;
  spajakhpp VARCHAR;
  dxtax  NUMERIC; 

BEGIN

	-- modul ini untuk simpan no serial berserta harga item saat pembelian --
	-- 23.06.15 --
	
	-- cek data pembelian --
	SELECT tbl_imdt.harga, tbl_imdt.potongan, tbl_imdt.pajak, tbl_imdt.satuan, tbl_imdt.jumlah
	INTO dharga_im, dpot_im, dpjk_im, satuan_im, djml_im
        FROM tbl_imdt 
	WHERE tbl_imdt.iddetail = pidetail AND tbl_imdt.notransaksi = pnotrs_new;

	-- cek konfigurasi sistem --
	SELECT confvalue INTO spajakhpp
	FROM tbl_conf 
	WHERE confname = 'PJKPPN_TO_HPP';

	dharga_im = dharga_im - (dharga_im * (dpot_im/100));

	IF (spajakhpp = '1') THEN

		dxtax = 100 + dpjk_im;
		dharga_im = ((100/dxtax) * dharga_im );
				
	END IF;
			
	dkonversi = getjumlahsatuan(pkodeitem, satuan_im);
	djmldasar = dkonversi * djml_im;
	dhrgdasar = div_value(dharga_im, dkonversi, 3);
	sstdasar  = getitemsatuandasar(pkodeitem);

	--RAISE 'HARGA DASAR = %, %' , dhrgdasar, pidetail ;

	UPDATE tbl_itemserial 
	SET kodeitem = pkodeitem,
	    dateupd = now(),
	    kodekantor = pkantor,
	    tipe = ptipe,
	    notransaksi = pnotrs_new,
	    iddetail = pidetail,
	    harga = dhrgdasar,
			origin_iddt = pidetail,
			origin_tipe = ptipe
	 WHERE (noserial = pnoserial) AND (notransaksi = pnotrs_old);
	

	UPDATE tbl_itemserialdt
	SET tipe = ptipe, 
	    notransaksi = pnotrs_new, 
	    iddetail = pidetail, 
	    kodeitem = pkodeitem,
	    kodekantor = pkantor,
	    dateupd = now(),
	    harga = dhrgdasar,
			origin_iddt = pidetail,
			origin_tipe = ptipe
	 WHERE (noserial = pnoserial) AND (notransaksi = pnotrs_old);
	    
	
	--INSERT INTO tbl_itemserial(noserial, kodeitem, dateupd, kodekantor, tipe, notransaksi, iddetail, harga)
	--VALUES(pnoserial, pkodeitem, now(), pkantor, ptipe, pnotrs, pidetail, dhrgdasar);

	--INSERT INTO tbl_itemserialdt(noserial, tipe, notransaksi, iddetail, kodeitem, kodekantor, dateupd, harga)
	--VALUES (pnoserial, ptipe,  pnotrs, pidetail, pkodeitem, pkantor, now(), dhrgdasar);
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_serialupdate(pidetail character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying, pnotrs_old character varying, pnotrs_new character varying) OWNER TO sysi5adm;

--
-- Name: hpp_im_serialupdate_rjflex(character varying, character varying, character varying, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_serialupdate_rjflex(pidetail character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying, pnotrs_old character varying, pnotrs_new character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  dharga_im NUMERIC; 
  dpot_im NUMERIC; 
  dpjk_im NUMERIC; 
  djml_im NUMERIC; 
  satuan_im VARCHAR;
  spajakhpp VARCHAR;
  dxtax  NUMERIC; 

BEGIN

	-- modul ini untuk simpan no serial berserta harga item saat pembelian --
	-- 23.06.15 --
	
	-- cek data pembelian --
	SELECT tbl_ikdt.harga, tbl_ikdt.potongan, tbl_ikdt.pajak, tbl_ikdt.satuan, tbl_ikdt.jumlah
	INTO dharga_im, dpot_im, dpjk_im, satuan_im, djml_im
        FROM tbl_ikdt 
	WHERE tbl_ikdt.iddetail = pidetail AND tbl_ikdt.notransaksi = pnotrs_new;

	-- cek konfigurasi sistem --
	SELECT confvalue INTO spajakhpp
	FROM tbl_conf 
	WHERE confname = 'PJKPPN_TO_HPP';

	dharga_im = getlastupdhp(pkodeitem);
	dharga_im = dharga_im - (dharga_im * (dpot_im/100));

	IF (spajakhpp = '1') THEN

		dxtax = 100 + dpjk_im;
		dharga_im = ((100/dxtax) * dharga_im );
				
	END IF;
			
	dkonversi = getjumlahsatuan(pkodeitem, satuan_im);
	djmldasar = dkonversi * djml_im;
	dhrgdasar = div_value(dharga_im, dkonversi, 3);
	sstdasar  = getitemsatuandasar(pkodeitem);

	--RAISE 'HARGA DASAR = %, %' , dhrgdasar, pidetail ;

	UPDATE tbl_itemserial 
	SET kodeitem = pkodeitem,
	    dateupd = now(),
	    kodekantor = pkantor,
	    tipe = ptipe,
	    notransaksi = pnotrs_new,
	    iddetail = pidetail,
	    harga = dhrgdasar,
			origin_iddt = pidetail,
			origin_tipe = ptipe
	 WHERE (noserial = pnoserial) AND (notransaksi = pnotrs_old);
	

	UPDATE tbl_itemserialdt
	SET tipe = ptipe, 
	    notransaksi = pnotrs_new, 
	    iddetail = pidetail, 
	    kodeitem = pkodeitem,
	    kodekantor = pkantor,
	    dateupd = now(),
	    harga = dhrgdasar,
			origin_iddt = pidetail,
			origin_tipe = ptipe
	 WHERE (noserial = pnoserial) AND (notransaksi = pnotrs_old);
	    
	
	--INSERT INTO tbl_itemserial(noserial, kodeitem, dateupd, kodekantor, tipe, notransaksi, iddetail, harga)
	--VALUES(pnoserial, pkodeitem, now(), pkantor, ptipe, pnotrs, pidetail, dhrgdasar);

	--INSERT INTO tbl_itemserialdt(noserial, tipe, notransaksi, iddetail, kodeitem, kodekantor, dateupd, harga)
	--VALUES (pnoserial, ptipe,  pnotrs, pidetail, pkodeitem, pkantor, now(), dhrgdasar);
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_serialupdate_rjflex(pidetail character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying, pnotrs_old character varying, pnotrs_new character varying) OWNER TO sysi5adm;

--
-- Name: hpp_im_serialupdate_rjflex_v3(character varying, character varying, character varying, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_serialupdate_rjflex_v3(pidetail character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying, pnotrs_old character varying, pnotrs_new character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  dharga_im NUMERIC; 
  dpot_im NUMERIC; 
  dpjk_im NUMERIC; 
  djml_im NUMERIC; 
  djml_im_konv NUMERIC; 
  satuan_im VARCHAR;
  spajakhpp VARCHAR;
  dxtax  NUMERIC; 

BEGIN

	-- modul ini untuk simpan no serial berserta harga item saat pembelian --
	-- 23.06.15 --
	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --
	
	-- cek data pembelian --
	SELECT tbl_ikdt.harga, tbl_ikdt.potongan, tbl_ikdt.pajak, tbl_ikdt.satuan, tbl_ikdt.jumlah, tbl_ikdt.jmlkonversi 
	INTO dharga_im, dpot_im, dpjk_im, satuan_im, djml_im, djml_im_konv
        FROM tbl_ikdt 
	WHERE tbl_ikdt.iddetail = pidetail AND tbl_ikdt.notransaksi = pnotrs_new;

	-- cek konfigurasi sistem --
	SELECT confvalue INTO spajakhpp
	FROM tbl_conf 
	WHERE confname = 'PJKPPN_TO_HPP';

	dharga_im = getlastupdhp(pkodeitem); -- ambil harga pokok di master --
	dharga_im = dharga_im - (dharga_im * (dpot_im/100));

	IF (spajakhpp = '1') THEN

		dxtax = 100 + dpjk_im;
		dharga_im = ((100/dxtax) * dharga_im );
				
	END IF;
			
	-- dkonversi = getjumlahsatuan(pkodeitem, satuan_im);
	djmldasar = djml_im_konv * djml_im;
	dhrgdasar = div_value(dharga_im, djml_im_konv, 3);
	-- sstdasar  = getitemsatuandasar(pkodeitem);

	--RAISE 'HARGA DASAR = %, %' , dhrgdasar, pidetail ;

	UPDATE tbl_itemserial 
	SET kodeitem = pkodeitem,
	    dateupd = now(),
	    kodekantor = pkantor,
	    tipe = ptipe,
	    notransaksi = pnotrs_new,
	    iddetail = pidetail,
	    harga = dhrgdasar,
			origin_iddt = pidetail,
			origin_tipe = ptipe
	 WHERE (noserial = pnoserial) AND (notransaksi = pnotrs_old);
	

	UPDATE tbl_itemserialdt
	SET tipe = ptipe, 
	    notransaksi = pnotrs_new, 
	    iddetail = pidetail, 
	    kodeitem = pkodeitem,
	    kodekantor = pkantor,
	    dateupd = now(),
	    harga = dhrgdasar,
			origin_iddt = pidetail,
			origin_tipe = ptipe
	 WHERE (noserial = pnoserial) AND (notransaksi = pnotrs_old);
	    
	
	--INSERT INTO tbl_itemserial(noserial, kodeitem, dateupd, kodekantor, tipe, notransaksi, iddetail, harga)
	--VALUES(pnoserial, pkodeitem, now(), pkantor, ptipe, pnotrs, pidetail, dhrgdasar);

	--INSERT INTO tbl_itemserialdt(noserial, tipe, notransaksi, iddetail, kodeitem, kodekantor, dateupd, harga)
	--VALUES (pnoserial, ptipe,  pnotrs, pidetail, pkodeitem, pkantor, now(), dhrgdasar);
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_serialupdate_rjflex_v3(pidetail character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying, pnotrs_old character varying, pnotrs_new character varying) OWNER TO sysi5adm;

--
-- Name: hpp_im_serialupdate_v3(character varying, character varying, character varying, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_serialupdate_v3(pidetail character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying, pnotrs_old character varying, pnotrs_new character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  dharga_im NUMERIC; 
  dpot_im NUMERIC; 
  dpot_im2 NUMERIC; 
  dpot_im3 NUMERIC; 
  dpot_im4 NUMERIC; 
  dpjk_im NUMERIC; 
  djml_im NUMERIC; 
  djml_im_konv NUMERIC; 
  satuan_im VARCHAR;
  spajakhpp VARCHAR;
  dxtax  NUMERIC; 

BEGIN

	-- modul ini untuk simpan no serial berserta harga item saat pembelian --
	-- 23.06.15 --
	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --
	
	-- cek data pembelian --
	SELECT tbl_imdt.harga, tbl_imdt.potongan, tbl_imdt.potongan2, tbl_imdt.potongan3, tbl_imdt.potongan4, tbl_imdt.pajak, tbl_imdt.satuan, tbl_imdt.jumlah, tbl_imdt.jmlkonversi 
	INTO dharga_im, dpot_im, dpot_im2, dpot_im3, dpot_im4, dpjk_im, satuan_im, djml_im, djml_im_konv
        FROM tbl_imdt 
	WHERE tbl_imdt.iddetail = pidetail AND tbl_imdt.notransaksi = pnotrs_new;

	-- cek konfigurasi sistem --
	SELECT confvalue INTO spajakhpp
	FROM tbl_conf 
	WHERE confname = 'PJKPPN_TO_HPP';

	dharga_im = dharga_im - (dharga_im * (dpot_im/100));

	IF (dpot_im2 > 0) THEN
		dharga_im = dharga_im - (dharga_im * (dpot_im2/100));
	END IF;

	IF (dpot_im3 > 0) THEN
		dharga_im = dharga_im - (dharga_im * (dpot_im3/100));
	END IF;

	IF (dpot_im4 > 0) THEN
		dharga_im = dharga_im - (dharga_im * (dpot_im4/100));
	END IF;

	IF (spajakhpp = '1') THEN

		dxtax = 100 + dpjk_im;
		dharga_im = ((100/dxtax) * dharga_im );
				
	END IF;
			
	-- dkonversi = getjumlahsatuan(pkodeitem, satuan_im);
	djmldasar = djml_im_konv * djml_im;
	dhrgdasar = div_value(dharga_im, djml_im_konv, 3);
	-- sstdasar  = getitemsatuandasar(pkodeitem);

	--RAISE 'HARGA DASAR = %, %' , dhrgdasar, pidetail ;

	UPDATE tbl_itemserial 
	SET kodeitem = pkodeitem,
	    dateupd = now(),
	    kodekantor = pkantor,
	    tipe = ptipe,
	    notransaksi = pnotrs_new,
	    iddetail = pidetail,
	    harga = dhrgdasar,
			origin_iddt = pidetail,
			origin_tipe = ptipe
	 WHERE (noserial = pnoserial) AND (notransaksi = pnotrs_old);
	

	UPDATE tbl_itemserialdt
	SET tipe = ptipe, 
	    notransaksi = pnotrs_new, 
	    iddetail = pidetail, 
	    kodeitem = pkodeitem,
	    kodekantor = pkantor,
	    dateupd = now(),
	    harga = dhrgdasar,
			origin_iddt = pidetail,
			origin_tipe = ptipe
	 WHERE (noserial = pnoserial) AND (notransaksi = pnotrs_old);
	    
	
	--INSERT INTO tbl_itemserial(noserial, kodeitem, dateupd, kodekantor, tipe, notransaksi, iddetail, harga)
	--VALUES(pnoserial, pkodeitem, now(), pkantor, ptipe, pnotrs, pidetail, dhrgdasar);

	--INSERT INTO tbl_itemserialdt(noserial, tipe, notransaksi, iddetail, kodeitem, kodekantor, dateupd, harga)
	--VALUES (pnoserial, ptipe,  pnotrs, pidetail, pkodeitem, pkantor, now(), dhrgdasar);
	
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_serialupdate_v3(pidetail character varying, pnoserial character varying, pkodeitem character varying, ptipe character varying, pkantor character varying, pnotrs_old character varying, pnotrs_new character varying) OWNER TO sysi5adm;

--
-- Name: hpp_im_trf(character varying, character varying, character varying, timestamp without time zone, character varying, character varying, numeric, character varying, numeric, character varying, numeric, integer, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_trf(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pidetail_ori character varying, ptipe_ori character varying, piddetai_trf character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
BEGIN


	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --

	siddetail = pidetail || '-trs';
	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	dhrgdasar = div_value(pharga, dkonversi, pdesdigit);
	sstdasar  = getitemsatuandasar(pkodeitem);
	
	--UPDATE tbl_imdt SET jmlmasuk=djmldasar,satuandsr=sstdasar,hargadsr=dhrgdasar,
	--		       jmlsisa=(djmldasar+jmlrkeluar)-jmlkeluar-jmlrmasuk
	--WHERE iddetail = pidetail;

IF (ptipe = 'KI') THEN

	INSERT INTO tbl_item_im
	(iddetail,iddetailtrs,notransaksi,kodekantor,tanggal,tipe,matauang,
	rate,kodeitem,jumlahdasar,satuandasar,hargadasar,masuk,
	keluar, sisa, sisa_konsi, flagavg,tgl_trs, ori_iddetail, ori_tipe,ori_id_trf)

	VALUES(siddetail, pidetail, pnotrs, pkantor, ptanggal, ptipe, pmu,
	prate, pkodeitem, djmldasar, sstdasar, dhrgdasar, djmldasar,
	0, djmldasar, djmldasar, 0, ptanggal, siddetail, ptipe,piddetai_trf);  

ELSE

	INSERT INTO tbl_item_im
	(iddetail,iddetailtrs,notransaksi,kodekantor,tanggal,tipe,matauang,
	rate,kodeitem,jumlahdasar,satuandasar,hargadasar,masuk,
	keluar, sisa, flagavg,tgl_trs, ori_iddetail, ori_tipe,ori_id_trf)

	VALUES(siddetail, pidetail, pnotrs, pkantor, ptanggal, ptipe, pmu,
	prate, pkodeitem, djmldasar, sstdasar, dhrgdasar, djmldasar,
	0, djmldasar, 0, ptanggal, pidetail_ori, ptipe_ori,piddetai_trf);  

END IF;
				
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_trf(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pidetail_ori character varying, ptipe_ori character varying, piddetai_trf character varying) OWNER TO sysi5adm;

--
-- Name: hpp_im_trf_v3(character varying, character varying, character varying, timestamp without time zone, character varying, character varying, numeric, character varying, numeric, character varying, numeric, integer, character varying, character varying, character varying, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_trf_v3(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pidetail_ori character varying, ptipe_ori character varying, piddetai_trf character varying, pkonversi numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
BEGIN


	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --
	
	siddetail = pidetail || '-trs';
	-- dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = pkonversi * pjumlah;
	djmldasar = ROUND(djmldasar, 3); -- FIX 28.08.19
	
	dhrgdasar = div_value(pharga, pkonversi, pdesdigit);
	sstdasar  = getitemsatuandasar(pkodeitem);
	
	--UPDATE tbl_imdt SET jmlmasuk=djmldasar,satuandsr=sstdasar,hargadsr=dhrgdasar,
	--		       jmlsisa=(djmldasar+jmlrkeluar)-jmlkeluar-jmlrmasuk
	--WHERE iddetail = pidetail;

IF (ptipe = 'KI') THEN

	INSERT INTO tbl_item_im
	(iddetail,iddetailtrs,notransaksi,kodekantor,tanggal,tipe,matauang,
	rate,kodeitem,jumlahdasar,satuandasar,hargadasar,masuk,
	keluar, sisa, sisa_konsi, flagavg,tgl_trs, ori_iddetail, ori_tipe,ori_id_trf)

	VALUES(siddetail, pidetail, pnotrs, pkantor, ptanggal, ptipe, pmu,
	prate, pkodeitem, djmldasar, sstdasar, dhrgdasar, djmldasar,
	0, djmldasar, djmldasar, 0, ptanggal, siddetail, ptipe,piddetai_trf);  

ELSE

	INSERT INTO tbl_item_im
	(iddetail,iddetailtrs,notransaksi,kodekantor,tanggal,tipe,matauang,
	rate,kodeitem,jumlahdasar,satuandasar,hargadasar,masuk,
	keluar, sisa, flagavg,tgl_trs, ori_iddetail, ori_tipe,ori_id_trf)

	VALUES(siddetail, pidetail, pnotrs, pkantor, ptanggal, ptipe, pmu,
	prate, pkodeitem, djmldasar, sstdasar, dhrgdasar, djmldasar,
	0, djmldasar, 0, ptanggal, pidetail_ori, ptipe_ori,piddetai_trf);  

END IF;
				
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_trf_v3(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pidetail_ori character varying, ptipe_ori character varying, piddetai_trf character varying, pkonversi numeric) OWNER TO sysi5adm;

--
-- Name: hpp_im_up(character varying, character varying, character varying, timestamp without time zone, character varying, character varying, numeric, character varying, numeric, character varying, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_up(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  dmasuk NUMERIC;
  dkeluar NUMERIC;
	dtransfer NUMERIC;
  dremasuk NUMERIC; 
  drekeluar NUMERIC; 
  dsisa NUMERIC; 
BEGIN
	siddetail = pidetail || '-trs';
	dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = dkonversi * pjumlah;
	dhrgdasar = div_value(pharga, dkonversi, pdesdigit);
	sstdasar  = getitemsatuandasar(pkodeitem);

	SELECT masuk , sisa, keluar, transfer, remasuk, rekeluar INTO dmasuk, dsisa, dkeluar, dtransfer, dremasuk, drekeluar
	FROM tbl_item_im
	WHERE (iddetailtrs = pidetail);

	IF ((djmldasar) - ((dkeluar - drekeluar) + dtransfer) - dremasuk) < 0 THEN
		RAISE 'Maaf Item : % tidak diubah atau dihapus, karena telah terjadi transaksi.' , pkodeitem;
	END IF;

	--12.09.18 off untuk antisipasi stok minus
	--IF ((djmldasar + drekeluar) - (dkeluar + dtransfer) - dremasuk) < 0 THEN
	--	RAISE 'Maaf Item : % tidak diubah atau dihapus, karena telah terjadi transaksi.' , pkodeitem;
	--END IF;	

IF (ptipe = 'KI') THEN

	UPDATE tbl_item_im SET 
	notransaksi = pnotrs,kodekantor = pkantor,tanggal = ptanggal, tgl_trs = NOW(), tipe = ptipe, matauang = pmu, --tambah simpan tgl_trs
	rate = prate, kodeitem = pkodeitem, jumlahdasar = djmldasar, satuandasar = sstdasar,hargadasar = dhrgdasar, masuk = djmldasar,
	sisa = (djmldasar + rekeluar) - (keluar + transfer) - remasuk,
	sisa_konsi = (djmldasar + rekeluar_konsi) - (keluar_konsi + transfer) - remasuk_konsi	
	WHERE (iddetailtrs = pidetail);

ELSE

	UPDATE tbl_item_im SET 
	notransaksi = pnotrs,kodekantor = pkantor,tanggal = ptanggal, tgl_trs = NOW(), tipe = ptipe, matauang = pmu, --tambah simpan tgl_trs
	rate = prate, kodeitem = pkodeitem, jumlahdasar = djmldasar, satuandasar = sstdasar,hargadasar = dhrgdasar, masuk = djmldasar,
	sisa = (djmldasar + rekeluar) - (keluar + transfer) - remasuk	
	WHERE (iddetailtrs = pidetail);
	
END IF;
				
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_up(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: hpp_im_up_v3(character varying, character varying, character varying, timestamp without time zone, character varying, character varying, numeric, character varying, numeric, character varying, numeric, integer, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_up_v3(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pkonversi numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
  dmasuk NUMERIC;
  dkeluar NUMERIC;
	dtransfer NUMERIC;
  dremasuk NUMERIC; 
  drekeluar NUMERIC; 
  dsisa NUMERIC; 
BEGIN

	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --

	siddetail = pidetail || '-trs';
	--dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = pkonversi * pjumlah;
	djmldasar = ROUND(djmldasar, 3); -- FIX 28.08.19
	
	dhrgdasar = div_value(pharga, pkonversi, pdesdigit);
	sstdasar  = getitemsatuandasar(pkodeitem);

	SELECT masuk , sisa, keluar, transfer, remasuk, rekeluar INTO dmasuk, dsisa, dkeluar, dtransfer, dremasuk, drekeluar
	FROM tbl_item_im
	WHERE (iddetailtrs = pidetail);


	IF ((djmldasar) - ((dkeluar - drekeluar) + dtransfer) - dremasuk) < 0 THEN
		RAISE 'Maaf Item : % tidak diubah atau dihapus, karena telah terjadi transaksi.' , pkodeitem;
	END IF;

	--12.09.18 off untuk antisipasi stok minus
	--IF ((djmldasar + drekeluar) - (dkeluar + dtransfer) - dremasuk) < 0 THEN
	--	RAISE 'Maaf Item : % tidak diubah atau dihapus, karena telah terjadi transaksi.' , pkodeitem;
	--END IF;	

IF (ptipe = 'KI') THEN

	UPDATE tbl_item_im SET 
	notransaksi = pnotrs,kodekantor = pkantor,tanggal = ptanggal, tgl_trs = NOW(), tipe = ptipe, matauang = pmu, --tambah simpan tgl_trs
	rate = prate, kodeitem = pkodeitem, jumlahdasar = djmldasar, satuandasar = sstdasar,hargadasar = dhrgdasar, masuk = djmldasar,
	sisa = (djmldasar + rekeluar) - (keluar + transfer) - remasuk,
	sisa_konsi = (djmldasar + rekeluar_konsi) - (keluar_konsi + transfer) - remasuk_konsi	
	WHERE (iddetailtrs = pidetail);

ELSE

	UPDATE tbl_item_im SET 
	notransaksi = pnotrs,kodekantor = pkantor,tanggal = ptanggal, tgl_trs = NOW(), tipe = ptipe, matauang = pmu, --tambah simpan tgl_trs
	rate = prate, kodeitem = pkodeitem, jumlahdasar = djmldasar, satuandasar = sstdasar,hargadasar = dhrgdasar, masuk = djmldasar,
	sisa = (djmldasar + rekeluar) - (keluar + transfer) - remasuk	
	WHERE (iddetailtrs = pidetail);
	
END IF;
				
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_up_v3(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pkonversi numeric) OWNER TO sysi5adm;

--
-- Name: hpp_im_v3(character varying, character varying, character varying, timestamp without time zone, character varying, character varying, numeric, character varying, numeric, character varying, numeric, integer, character varying, character varying, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION hpp_im_v3(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pidetail_ori character varying, ptipe_ori character varying, pkonversi numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dkonversi NUMERIC;
  djmldasar NUMERIC;
  dhrgdasar NUMERIC; 
  siddetail VARCHAR;
  sstdasar  VARCHAR;
BEGIN


	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --

	siddetail = pidetail || '-trs';
	--dkonversi = getjumlahsatuan(pkodeitem, psatuan);
	djmldasar = pkonversi * pjumlah;
	djmldasar = ROUND(djmldasar, 3); -- FIX 28.08.19
	
	dhrgdasar = div_value(pharga, pkonversi, pdesdigit);
	sstdasar  = getitemsatuandasar(pkodeitem);
	
	--UPDATE tbl_imdt SET jmlmasuk=djmldasar,satuandsr=sstdasar,hargadsr=dhrgdasar,
	--		       jmlsisa=(djmldasar+jmlrkeluar)-jmlkeluar-jmlrmasuk
	--WHERE iddetail = pidetail;

IF (ptipe = 'KI') THEN

	INSERT INTO tbl_item_im
	(iddetail,iddetailtrs,notransaksi,kodekantor,tanggal,tipe,matauang,
	rate,kodeitem,jumlahdasar,satuandasar,hargadasar,masuk,
	keluar, sisa, sisa_konsi, flagavg,tgl_trs, ori_iddetail, ori_tipe)

	VALUES(siddetail, pidetail, pnotrs, pkantor, ptanggal, ptipe, pmu,
	prate, pkodeitem, djmldasar, sstdasar, dhrgdasar, djmldasar,
	0, djmldasar, djmldasar, 0, NOW(), siddetail, ptipe);  

ELSE

	INSERT INTO tbl_item_im
	(iddetail,iddetailtrs,notransaksi,kodekantor,tanggal,tipe,matauang,
	rate,kodeitem,jumlahdasar,satuandasar,hargadasar,masuk,
	keluar, sisa, flagavg,tgl_trs, ori_iddetail, ori_tipe)

	VALUES(siddetail, pidetail, pnotrs, pkantor, ptanggal, ptipe, pmu,
	prate, pkodeitem, djmldasar, sstdasar, dhrgdasar, djmldasar,
	0, djmldasar, 0, NOW(), pidetail_ori, ptipe_ori);  

END IF;
				
	RETURN 0;
	
END;
$$;


ALTER FUNCTION public.hpp_im_v3(pidetail character varying, pnotrs character varying, pkantor character varying, ptanggal timestamp without time zone, ptipe character varying, pmu character varying, prate numeric, pkodeitem character varying, pjumlah numeric, psatuan character varying, pharga numeric, pdesdigit integer, pidetail_ori character varying, ptipe_ori character varying, pkonversi numeric) OWNER TO sysi5adm;

--
-- Name: jmlbyrtunai(numeric, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION jmlbyrtunai(dtotalakhir numeric, djmltunai numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
	DECLARE dhasil NUMERIC;
BEGIN

	IF (djmltunai > dtotalakhir) THEN
		dhasil = dtotalakhir;
	ELSE	
		dhasil = djmltunai;
	END IF;
	
RETURN dhasil;
END;
$$;


ALTER FUNCTION public.jmlbyrtunai(dtotalakhir numeric, djmltunai numeric) OWNER TO sysi5adm;

--
-- Name: jmlbyrtunai_v2(numeric, numeric, numeric, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION jmlbyrtunai_v2(dtotalakhir numeric, ddp numeric, ddeposit numeric, djmltunai numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
	DECLARE dtotal NUMERIC;
	DECLARE dhasil NUMERIC;
BEGIN
		
	--UPDATE ULANG--
	--051218--

	dtotal = dtotalakhir - ddp - ddeposit; -- 01.08.18 patch

	IF (djmltunai > dtotal) THEN
		dhasil = dtotal;
	ELSE	
		dhasil = djmltunai;
	END IF;
	
RETURN dhasil;
END;
$$;


ALTER FUNCTION public.jmlbyrtunai_v2(dtotalakhir numeric, ddp numeric, ddeposit numeric, djmltunai numeric) OWNER TO sysi5adm;

--
-- Name: last_element(anyelement, anyelement); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION last_element(anyelement, anyelement) RETURNS anyelement
    LANGUAGE sql IMMUTABLE
    AS $_$ SELECT $2; $_$;


ALTER FUNCTION public.last_element(anyelement, anyelement) OWNER TO sysi5adm;

--
-- Name: numtrans_getnum(character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION numtrans_getnum(pidtrs character varying, pdept character varying) RETURNS character varying
    LANGUAGE plpgsql
    AS $$
DECLARE  
  retval VARCHAR;
  pslot1 VARCHAR;
  pslot2 VARCHAR;
  pslot3 VARCHAR;
  pslot4 VARCHAR;
  pslot5 VARCHAR;
  rslot1 VARCHAR;
  rslot2 VARCHAR;
  rslot3 VARCHAR;
  rslot4 VARCHAR;
  rslot5 VARCHAR;
  psep1 VARCHAR;
  psep2 VARCHAR;
  psep3 VARCHAR;
  psep4 VARCHAR;
  presetid VARCHAR; 
  pnumdgt VARCHAR;
  plastgen timestamp without time zone;

  pcountnum NUMERIC;
  pcurrym VARCHAR;
  plastym VARCHAR;
  preset BOOLEAN;
BEGIN
     preset = false;
     retval = '';
     SELECT coalesce(slot1,''), coalesce(slot2,''), coalesce(slot3,''), 
	    coalesce(slot4,''), coalesce(slot5,''), coalesce(sep1,''), 
	    coalesce(sep2,''), coalesce(sep3,''), coalesce(sep4,''), coalesce(resetid,'YY'), coalesce(numdgt,0), coalesce(lastgen,now())
     INTO pslot1, pslot2, pslot3, pslot4, pslot5, psep1, psep2, psep3, psep4, presetid, pnumdgt, plastgen
     FROM tbl_formatnotr WHERE (TrID = pidtrs) AND (kantor = pdept);

     IF (presetid = 'YM') THEN

	pcurrym = to_char(now(),'YYYYMM');
	plastym = to_char(plastgen,'YYYYMM');

	IF (pcurrym > plastym) THEN	
	   preset = true;
	END IF;
	     
     ELSEIF (presetid = 'YY') THEN

	pcurrym = to_char(now(),'YYYY');
	plastym = to_char(plastgen,'YYYY');

	IF (pcurrym > plastym) THEN	
	   preset = true;
	END IF;
	
     END IF;

     -- 04.05.19 add TRIM karena ada potensi karakter kosong --   
     rslot1 = TRIM(numtrans_processnum(pidtrs, pdept, pslot1, preset));
     rslot2 = TRIM(numtrans_processnum(pidtrs, pdept, pslot2, preset));
     rslot3 = TRIM(numtrans_processnum(pidtrs, pdept, pslot3, preset));
     rslot4 = TRIM(numtrans_processnum(pidtrs, pdept, pslot4, preset));
     rslot5 = TRIM(numtrans_processnum(pidtrs, pdept, pslot5, preset));
     
     retval = rslot1 || psep1 || rslot2 || psep2 || rslot3 || psep3 || rslot4 || psep4 || rslot5;

     UPDATE tbl_formatnotr SET
     notransaksi = retval
     WHERE (TrID = pidtrs) AND (kantor = pdept);

     RETURN retval;
     
END;

 $$;


ALTER FUNCTION public.numtrans_getnum(pidtrs character varying, pdept character varying) OWNER TO sysi5adm;

--
-- Name: numtrans_processnum(character varying, character varying, character varying, boolean); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION numtrans_processnum(pidtrs character varying, pdept character varying, pcode character varying, preset boolean) RETURNS character varying
    LANGUAGE plpgsql
    AS $$
DECLARE  
  retval VARCHAR;
  pcnt NUMERIC;
  pnumdgt INT;
  pnol  VARCHAR;
BEGIN
     
     retval = '';

	IF (pcode = '[BLN]') THEN
		retval = to_char(now(),'MM');
	ELSEIF (pcode = '[THN]') THEN
		retval = to_char(now(),'YY');
	ELSEIF (pcode = '[THN4]') THEN
		retval = to_char(now(),'YYYY');
	ELSEIF (pcode = '[BLNTHN]') THEN
		retval = to_char(now(),'MMYY');
	ELSEIF (pcode = '[DEPT]') THEN
		retval = pdept;
	ELSEIF (pcode = '[CNT]') THEN
	
	SELECT COALESCE(numdgt, 0)
	INTO pnumdgt
	FROM tbl_formatnotr WHERE (TrID = pidtrs) AND (kantor = pdept);
	
	
	SELECT COALESCE(nomor, 0) INTO pcnt
	FROM tbl_formatnotr WHERE (TrID = pidtrs) AND (kantor = pdept);

	IF (preset) THEN
	   pcnt = 1;
	ELSE
	   pcnt = pcnt + 1;
	END IF;
	
	pnol = repeat('0', pnumdgt); 

	IF (pnumdgt <= 0) THEN
	    retval = pcnt;
	ELSE
	    retval = to_char(pcnt, pnol);
	END IF;
	
	UPDATE tbl_formatnotr SET
	nomor = pcnt,
	lastgen = now()
	WHERE (TrID = pidtrs) AND (kantor = pdept);
		
     ELSE
	retval = pcode;
     END IF;
     
     RETURN retval;
     
END;

 $$;


ALTER FUNCTION public.numtrans_processnum(pidtrs character varying, pdept character varying, pcode character varying, preset boolean) OWNER TO sysi5adm;

--
-- Name: piutang_trs_blok_delete(); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION piutang_trs_blok_delete() RETURNS trigger
    LANGUAGE plpgsql
    AS $$

DECLARE 

	notrs_piutang VARCHAR;
	notrs_bayar VARCHAR;

BEGIN

	notrs_piutang = '';
	notrs_bayar   = '';
	
	SELECT notrsmasuk, notransaksi INTO notrs_bayar, notrs_piutang
	FROM tbl_byrpiutangdt
	WHERE notrsmasuk = OLD.notransaksi;

	IF (notrs_bayar <> '') THEN
		RAISE 'Maaf Transaksi sudah masuk pada Pembayaran Piutang Nomor : %, silahkan hapus pembayaran terlebih dahulu.', notrs_piutang;
	END IF;    

	SELECT notrsmasuk, notransaksi INTO notrs_bayar, notrs_piutang
	FROM tbl_byrkomisislsdt
	WHERE notrsmasuk = OLD.notransaksi;

	IF (notrs_bayar <> '') THEN
		RAISE 'Maaf Transaksi sudah masuk pada Pembayaran Sales Nomor : %, silahkan hapus pembayaran terlebih dahulu.', notrs_piutang;
	END IF;    


	RETURN OLD;	



END;

$$;


ALTER FUNCTION public.piutang_trs_blok_delete() OWNER TO sysi5adm;

--
-- Name: pot_pel(character varying, character varying, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION pot_pel(kodepel character varying, pkodeitem character varying, jumlah numeric) RETURNS SETOF record
    LANGUAGE plpgsql
    AS $_$     
DECLARE 
	open_id ALIAS FOR $1;
	result RECORD;
	tipepot VARCHAR(10);
	pelgroup VARCHAR(50);
	potgroup NUMERIC;

	respot1 NUMERIC;
	respot2 NUMERIC;
	respot3 NUMERIC;
	respot4 NUMERIC;
	
BEGIN
	
	respot1 = 0;
	respot2 = 0;
	respot3 = 0;
	respot4 = 0;

	SELECT tbl_supel.tipepot, tbl_supelgrup.potongan, tbl_supel.kgrup INTO tipepot, potgroup, pelgroup
	FROM public.tbl_supel, public.tbl_supelgrup
	WHERE 
	  tbl_supelgrup.kgrup = tbl_supel.kgrup 
	  AND tbl_supel.kode = kodepel;

	IF (tipepot = '') THEN
		respot1 = 0;
		respot2 = 0;
		respot3 = 0;
		respot4 = 0;
	ELSEIF (tipepot = 'GI') THEN 
		respot1 = potgroup;
		respot2 = 0;
		respot3 = 0;
		respot4 = 0;
	ELSEIF (tipepot = 'GF' ) THEN
		respot1 = potgroup;
		respot2 = 0;
		respot3 = 0;
		respot4 = 0;
	ELSEIF (tipepot = 'DI') THEN

		SELECT pot1,pot2,pot3,pot4 INTO respot1, respot2, respot3, respot4
		FROM tbl_itempotongan
		WHERE (kodeitem = pkodeitem) AND (kodegrup = pelgroup);

	END IF;
	
	RETURN QUERY SELECT tipepot, respot1, respot2, respot3, respot4;
	
 

END;
$_$;


ALTER FUNCTION public.pot_pel(kodepel character varying, pkodeitem character varying, jumlah numeric) OWNER TO sysi5adm;

--
-- Name: proses_item_mutasi(integer, integer, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION proses_item_mutasi(pbulan integer, ptahun integer, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
	DECLARE sKantor  VARCHAR(100);
	DECLARE tmpBulanSblm NUMERIC DEFAULT 0;
	DECLARE tmpTahunSblm NUMERIC DEFAULT 0;     
BEGIN

	IF (pbulan = 1) THEN
		tmpBulanSblm = 12;
		tmpTahunSblm = ptahun - 1;
	ELSE
		tmpBulanSblm = pbulan - 1;
		tmpTahunSblm = ptahun;
	END IF;
    
	DELETE FROM tbl_item_rekap WHERE (bulan = PBulan) AND 
	(tahun = PTahun);

	INSERT INTO tbl_item_rekap(kodeitem, kodekantor, bulan, tahun, satuan, 
	awal, awal_total, masuk, masuk_total, keluar, keluar_total)

	SELECT kodeitem, kodekantor, bulan, tahun, satuan, sum(awal), sum(awal_total),
	sum(masuk), sum(masuk_total), sum(keluar), sum(keluar_total) 
	FROM (

		-- SALDO AWAL REKAP --
		SELECT 
		  tbl_item_rekap.kodeitem,
		  tbl_item_rekap.kodekantor,
		  pbulan as bulan, ptahun as tahun,
		  tbl_item_rekap.satuan,
		  tbl_item_rekap.akhir as awal,		  
		  tbl_item_rekap.akhir_total as awal_total,
		  0 AS masuk,0 as masuk_total,
		  0 as keluar,0 as keluar_total,
		  0 as akhir,0 as akhir_total
		FROM
		  tbl_item_rekap
		WHERE
		  (bulan = tmpBulanSblm) AND 
		  (tahun = tmpTahunSblm)	
	      
		UNION ALL
		-- SALDO AWAL INPUT FORM --
		SELECT 
		  tbl_item_im.kodeitem,
		  tbl_item_im.kodekantor,
		  pbulan as bulan, ptahun as tahun,
		  tbl_item_im.satuandasar,		  
		  SUM(tbl_item_im.jumlahdasar) AS awal,
		  SUM(tbl_item_im.hargadasar * tbl_item_im.jumlahdasar) AS awal_total,
		  0 AS masuk,0 as masuk_total,
		  0 as keluar,0 as keluar_total,
		  0 as akhir,0 as akhir_total
		FROM
		  tbl_item_im
		WHERE
		  ((date_part('month', Tanggal) = PBulan) AND 
		  (date_part('year' , Tanggal) = PTahun)) AND
		  (tbl_item_im.tipe = 'SA')
		GROUP BY
		  tbl_item_im.kodekantor,
		  tbl_item_im.kodeitem,
		  tbl_item_im.satuandasar

		UNION ALL
	    	 
		SELECT 
		  tbl_item_im.kodeitem,
		  tbl_item_im.kodekantor,
		  pbulan as bulan, ptahun as tahun,
		  tbl_item_im.satuandasar,
		  0,0,
		  SUM(tbl_item_im.jumlahdasar) AS masuk,
		  SUM(tbl_item_im.hargadasar * tbl_item_im.jumlahdasar) AS masuk_total,
		  0,0,0,0
		FROM
		  tbl_item_im
		WHERE
		  ((date_part('month', Tanggal) = PBulan) AND 
		  (date_part('year' , Tanggal) = PTahun)) AND
		  (tbl_item_im.tipe <> 'SA' AND tbl_item_im.tipe <> 'ITEM-SA')
		GROUP BY
		  tbl_item_im.kodekantor,
		  tbl_item_im.kodeitem,
		  tbl_item_im.satuandasar
	      
		UNION ALL

		SELECT 
		  tbl_item_ik.kodeitem,
		  tbl_item_ik.kodekantor,
		  pbulan as bulan, ptahun as tahun,
		  tbl_item_ik.satuandasar,
		  0,0,0,0,
		  SUM(tbl_item_ik.jumlahdasar) AS keluar,
		  SUM(tbl_item_ik.hargadasar * tbl_item_ik.jumlahdasar) AS keluar_total,
		  0,0
		FROM
		  tbl_item_ik
		WHERE
		  ((date_part('month', Tanggal) = PBulan) AND 
		  (date_part('year' , Tanggal) = PTahun))
		GROUP BY
		  tbl_item_ik.kodeitem,
		  tbl_item_ik.kodekantor,
		  tbl_item_ik.satuandasar
      
	) AS tbl_tmpz
      
	GROUP BY  kodeitem, kodekantor, bulan, tahun, satuan;


	UPDATE tbl_item_rekap SET
	awal_nilai = div_value(tbl_item_rekap.awal_total, tbl_item_rekap.awal, pdesdigit),
	masuk_nilai = div_value(tbl_item_rekap.masuk_total, tbl_item_rekap.masuk, pdesdigit),
	keluar_nilai = div_value(tbl_item_rekap.keluar_total, tbl_item_rekap.keluar, pdesdigit),
	akhir = (tbl_item_rekap.awal + tbl_item_rekap.masuk) - tbl_item_rekap.keluar,
	akhir_total = (tbl_item_rekap.awal_total + tbl_item_rekap.masuk_total) - tbl_item_rekap.keluar_total,
	akhir_nilai = div_value(
		((tbl_item_rekap.awal_total + tbl_item_rekap.masuk_total) - tbl_item_rekap.keluar_total),
		((tbl_item_rekap.awal + tbl_item_rekap.masuk) - tbl_item_rekap.keluar), 
		pdesdigit);
	

RETURN 0;
END;
$$;


ALTER FUNCTION public.proses_item_mutasi(pbulan integer, ptahun integer, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: proses_tko(character varying, character varying, numeric, numeric, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION proses_tko(siddetail character varying, skditem character varying, jml_new numeric, jml_old numeric, ssatuan character varying, skdsupel character varying, snota character varying, stipetransaksi character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

	DECLARE dSisa NUMERIC DEFAULT 0;
	DECLARE dJmlKeluar_old NUMERIC DEFAULT 0;
	DECLARE dJmlrKeluar_old NUMERIC DEFAULT 0;
	DECLARE dQty NUMERIC DEFAULT 0;
	DECLARE sNotransaksi VARCHAR(100);
	DECLARE sidDetail_old VARCHAR(100);
	DECLARE dRes NUMERIC ;
	DECLARE sDone NUMERIC DEFAULT 0;


	DECLARE dJmlKonversi NUMERIC DEFAULT 0;
	-- untuk mengecek jumlah sisa dari konsinyasi keluar


	DECLARE curJmlSisa CURSOR FOR
	SELECT  
	(tbl_ikdt.jumlah * getjumlahsatuan(tbl_ikdt.kodeitem, tbl_ikdt.satuan) - tbl_ikdt.jmlkeluar - tbl_ikdt.jmlrkeluar) AS sisa,
	tbl_ikdt.jmlkeluar,
	tbl_ikdt.jmlrkeluar,
	tbl_ikdt.notransaksi,
	tbl_ikdt.iddetail
	FROM
	tbl_ikdt
	INNER JOIN tbl_ikhd ON tbl_ikdt.notransaksi = tbl_ikhd.notransaksi
	WHERE
	tbl_ikdt.kodeitem = skditem AND
	tbl_ikhd.notransaksi = snota 
	ORDER BY
	tbl_ikdt.nobaris ASC, tbl_ikdt.iddetail ASC;

	DECLARE curJmlSisaKurang CURSOR FOR
	SELECT  
	(tbl_ikdt.jumlah * getjumlahsatuan(tbl_ikdt.kodeitem, tbl_ikdt.satuan) - tbl_ikdt.jmlkeluar - tbl_ikdt.jmlrkeluar) AS sisa,
	tbl_ikdt.jmlkeluar,
	tbl_ikdt.jmlrkeluar,
	tbl_ikdt.notransaksi,
	tbl_ikdt.iddetail
	FROM
	tbl_ikdt
	INNER JOIN tbl_ikhd ON tbl_ikdt.notransaksi = tbl_ikhd.notransaksi
	WHERE
	tbl_ikdt.kodeitem = skditem AND
	tbl_ikhd.notransaksi = snota 
	ORDER BY
	tbl_ikdt.nobaris DESC, tbl_ikdt.iddetail DESC;


	DECLARE curTagihanDT CURSOR FOR
	SELECT
	tbl_tagihandt.notransaksi
	FROM
	tbl_tagihandt
	WHERE
	tbl_tagihandt.iddetail = siddetail;


BEGIN
	
	IF(jml_new<0) THEN
		RAISE 'Maaf Item : % jumlahnya tidak boleh minus (-). ' , skditem  ;
	END IF;
	--Jumlah konversinya 

	dRes =0;

	IF(jml_new > jml_old) THEN
		dJmlKonversi = jml_new - jml_old;
		OPEN curJmlSisa;
		
		LOOP
		FETCH curJmlSisa INTO dSisa, dJmlKeluar_old, dJmlrKeluar_old, sNotransaksi, sidDetail_old;
		
		EXIT WHEN NOT FOUND ;

		-- cek jumlah sisa KO
		IF((dSisa - dJmlKonversi) < 0) THEN
			IF(stipetransaksi = 'keluar') THEN
						RAISE 'Maaf Item : % tidak cukup untuk melakukan tangihan. ' , skditem  ;
			ELSEIF(stipetransaksi = 'retur') THEN
						RAISE 'Maaf Item : % tidak cukup untuk di retur. ' , skditem  ;
			END IF;
		END IF;
						
		--Apakah iddetail sudah ada apa tidak pada tabel tbl_tagihandt
		SELECT
		Count(tbl_tagihandt.iddetail) INTO dQty
		FROM
		tbl_tagihandt
		WHERE
		tbl_tagihandt.iddetail = siddetail AND tbl_tagihandt.notransaksi = sNotransaksi;

		IF(dSisa >= dJmlKonversi) THEN 
			IF(stipetransaksi = 'keluar') THEN
				UPDATE tbl_ikdt SET jmlkeluar = dJmlKeluar_old + dJmlKonversi where iddetail = sidDetail_old;
			ELSEIF(stipetransaksi = 'retur') THEN
				UPDATE tbl_ikdt SET jmlrkeluar = dJmlrKeluar_old + dJmlKonversi where iddetail = sidDetail_old;
			END IF;
			IF(dQty=0)THEN
				INSERT INTO tbl_tagihandt VALUES(siddetail, sNotransaksi);
				--RAISE 'simpan : %  ' , siddetail  ;
			END IF;
		sDone ='1';

		ELSE

			IF(stipetransaksi = 'keluar') THEN
				UPDATE tbl_ikdt SET jmlkeluar = jumlah where iddetail = sidDetail_old;
			ELSEIF(stipetransaksi = 'retur') THEN
				UPDATE tbl_ikdt SET jmlrkeluar = jumlah where iddetail = sidDetail_old;
			END IF;
			IF(dQty=0)THEN
				INSERT INTO tbl_tagihandt VALUES(siddetail, sNotransaksi);
				--RAISE 'simpan : %  ' , siddetail  ;
			END IF;
			dJmlKonversi = dJmlKonversi - dSisa;
		sDone ='0';
		END IF;


		EXIT WHEN sDone='1';
		END LOOP;
		CLOSE curJmlSisa;

	--Jumlah Keluar Berkurang
	ELSE

		dJmlKonversi = jml_old - jml_new;
		OPEN curJmlSisaKurang;
		LOOP
		
		FETCH curJmlSisaKurang INTO dSisa, dJmlKeluar_old, dJmlrKeluar_old, sNotransaksi, sidDetail_old;
		EXIT WHEN NOT FOUND;

			IF(stipetransaksi = 'keluar') THEN
			
				IF(dJmlKeluar_old >= dJmlKonversi) THEN 
					UPDATE tbl_ikdt SET jmlkeluar = dJmlKeluar_old - dJmlKonversi where iddetail = sidDetail_old;
					sDone ='1';
				ELSE
					UPDATE tbl_ikdt SET jmlkeluar = 0 where iddetail = sidDetail_old;
					dJmlKonversi = dJmlKonversi - dJmlKeluar_old;
					sDone ='0';
				END IF;

			ELSEIF(stipetransaksi = 'retur') THEN
			
				IF(dJmlrKeluar_old >= dJmlKonversi) THEN 
					UPDATE tbl_ikdt SET jmlrkeluar = dJmlrKeluar_old - dJmlKonversi where iddetail = sidDetail_old;
				sDone ='1';
				ELSE
					UPDATE tbl_ikdt SET jmlkeluar = 0 where iddetail = sidDetail_old;
					dJmlKonversi = dJmlKonversi - dJmlrKeluar_old;
				sDone ='0';
				END IF;
			END IF;

			EXIT WHEN sDone='1';
		END LOOP;
		CLOSE curJmlSisaKurang;
	END IF;

	--IF(stipetransaksi = 'keluar') THEN
		--	DELETE FROM tbl_tagihandt WHERE tbl_tagihandt.iddetail NOT IN(SELECT tbl_tagihikdt.iddetail FROM tbl_tagihikdt);
	--raise'OK Keluar';
	--ELSEIF(stipetransaksi = 'retur') THEN
		--	DELETE FROM tbl_tagihandt WHERE tbl_tagihandt.iddetail NOT IN(SELECT tbl_ikdt.iddetail FROM tbl_ikdt);
	--END IF;
	RETURN dRes;
END
$$;


ALTER FUNCTION public.proses_tko(siddetail character varying, skditem character varying, jml_new numeric, jml_old numeric, ssatuan character varying, skdsupel character varying, snota character varying, stipetransaksi character varying) OWNER TO sysi5adm;

--
-- Name: proses_tko_v3(character varying, character varying, numeric, numeric, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION proses_tko_v3(siddetail character varying, skditem character varying, jml_new numeric, jml_old numeric, ssatuan character varying, skdsupel character varying, snota character varying, stipetransaksi character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

	DECLARE dSisa NUMERIC DEFAULT 0;
	DECLARE dJmlKeluar_old NUMERIC DEFAULT 0;
	DECLARE dJmlrKeluar_old NUMERIC DEFAULT 0;
	DECLARE dQty NUMERIC DEFAULT 0;
	DECLARE sNotransaksi VARCHAR(100);
	DECLARE sidDetail_old VARCHAR(100);
	DECLARE dRes NUMERIC ;
	DECLARE sDone NUMERIC DEFAULT 0;


	DECLARE dJmlKonversi NUMERIC DEFAULT 0;
	-- untuk mengecek jumlah sisa dari konsinyasi keluar
	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --

	DECLARE curJmlSisa CURSOR FOR
	SELECT  
	((tbl_ikdt.jumlah * tbl_ikdt.jmlkonversi) - tbl_ikdt.jmlkeluar - tbl_ikdt.jmlrkeluar) AS sisa,
	tbl_ikdt.jmlkeluar,
	tbl_ikdt.jmlrkeluar,
	tbl_ikdt.notransaksi,
	tbl_ikdt.iddetail
	FROM
	tbl_ikdt
	INNER JOIN tbl_ikhd ON tbl_ikdt.notransaksi = tbl_ikhd.notransaksi
	WHERE
	tbl_ikdt.kodeitem = skditem AND
	tbl_ikdt.iddetail = snota 
	ORDER BY
	tbl_ikdt.nobaris ASC, tbl_ikdt.iddetail ASC;

	DECLARE curJmlSisaKurang CURSOR FOR
	SELECT  
	((tbl_ikdt.jumlah * tbl_ikdt.jmlkonversi) - tbl_ikdt.jmlkeluar - tbl_ikdt.jmlrkeluar) AS sisa,
	tbl_ikdt.jmlkeluar,
	tbl_ikdt.jmlrkeluar,
	tbl_ikdt.notransaksi,
	tbl_ikdt.iddetail
	FROM
	tbl_ikdt
	INNER JOIN tbl_ikhd ON tbl_ikdt.notransaksi = tbl_ikhd.notransaksi
	WHERE
	tbl_ikdt.kodeitem = skditem AND
	tbl_ikdt.iddetail = snota 
	ORDER BY
	tbl_ikdt.nobaris DESC, tbl_ikdt.iddetail DESC;


	DECLARE curTagihanDT CURSOR FOR
	SELECT
	tbl_tagihandt.notransaksi
	FROM
	tbl_tagihandt
	WHERE
	tbl_tagihandt.iddetail = siddetail;


BEGIN
	
	IF(jml_new<0) THEN
		RAISE 'Maaf Item : % jumlahnya tidak boleh minus (-). ' , skditem  ;
	END IF;
	--Jumlah konversinya 

	dRes =0;
	
	

	IF(jml_new > jml_old) THEN
		dJmlKonversi = jml_new - jml_old;

		OPEN curJmlSisa;
		
		LOOP
		FETCH curJmlSisa INTO dSisa, dJmlKeluar_old, dJmlrKeluar_old, sNotransaksi, sidDetail_old;
		
		
		EXIT WHEN NOT FOUND ;

		-- cek jumlah sisa KO
		IF((dSisa - dJmlKonversi) < 0) THEN
			IF(stipetransaksi = 'keluar') THEN
						RAISE 'Maaf Item : % tidak cukup untuk melakukan tangihan. ' , skditem  ;
			ELSEIF(stipetransaksi = 'retur') THEN
						RAISE 'Maaf Item : % tidak cukup untuk di retur. ' , skditem  ;
			END IF;
		END IF;
						
		--Apakah iddetail sudah ada apa tidak pada tabel tbl_tagihandt
		SELECT
		Count(tbl_tagihandt.iddetail) INTO dQty
		FROM
		tbl_tagihandt
		WHERE
		tbl_tagihandt.iddetail = siddetail AND tbl_tagihandt.notransaksi = sNotransaksi;
		IF(dSisa >= dJmlKonversi) THEN 
			IF(stipetransaksi = 'keluar') THEN
				UPDATE tbl_ikdt SET jmlkeluar = dJmlKeluar_old + dJmlKonversi where iddetail = sidDetail_old;
			ELSEIF(stipetransaksi = 'retur') THEN
				UPDATE tbl_ikdt SET jmlrkeluar = dJmlrKeluar_old + dJmlKonversi where iddetail = sidDetail_old;
			END IF;
			IF(dQty=0)THEN
				INSERT INTO tbl_tagihandt VALUES(siddetail, sNotransaksi);
				--RAISE 'simpan : %  ' , siddetail  ;
			END IF;
		sDone ='1';

		ELSE
			IF(stipetransaksi = 'keluar') THEN
				UPDATE tbl_ikdt SET jmlkeluar = 0 where iddetail = sidDetail_old;
			ELSEIF(stipetransaksi = 'retur') THEN
				UPDATE tbl_ikdt SET jmlrkeluar = 0 where iddetail = sidDetail_old;
			END IF;
			IF(dQty=0)THEN
				INSERT INTO tbl_tagihandt VALUES(siddetail, sNotransaksi);
				--RAISE 'simpan : %  ' , siddetail  ;
			END IF;
			dJmlKonversi = dJmlKonversi - dSisa;
		sDone ='0';
		END IF;


		EXIT WHEN sDone='1';
		END LOOP;
		CLOSE curJmlSisa;

	--Jumlah Keluar Berkurang
	ELSE

		dJmlKonversi = jml_old - jml_new;
		OPEN curJmlSisaKurang;
		LOOP
		
		FETCH curJmlSisaKurang INTO dSisa, dJmlKeluar_old, dJmlrKeluar_old, sNotransaksi, sidDetail_old;
		EXIT WHEN NOT FOUND;
			
			IF(stipetransaksi = 'keluar') THEN
			
				IF(dJmlKeluar_old >= dJmlKonversi) THEN 
					UPDATE tbl_ikdt SET jmlkeluar = dJmlKeluar_old - dJmlKonversi where iddetail = sidDetail_old;
					sDone ='1';
				ELSE
					UPDATE tbl_ikdt SET jmlkeluar = 0 where iddetail = sidDetail_old;
					dJmlKonversi = dJmlKonversi - dJmlKeluar_old;
					sDone ='0';
				END IF;

			ELSEIF(stipetransaksi = 'retur') THEN
			
				IF(dJmlrKeluar_old >= dJmlKonversi) THEN 
					UPDATE tbl_ikdt SET jmlrkeluar = dJmlrKeluar_old - dJmlKonversi where iddetail = sidDetail_old;
				sDone ='1';
				ELSE
					UPDATE tbl_ikdt SET jmlrkeluar = 0 where iddetail = sidDetail_old;
					dJmlKonversi = dJmlKonversi - dJmlrKeluar_old;
				sDone ='0';
				END IF;
			END IF;

			EXIT WHEN sDone='1';
		END LOOP;
		CLOSE curJmlSisaKurang;
	END IF;

	--IF(stipetransaksi = 'keluar') THEN
		--	DELETE FROM tbl_tagihandt WHERE tbl_tagihandt.iddetail NOT IN(SELECT tbl_tagihikdt.iddetail FROM tbl_tagihikdt);
	--raise'OK Keluar';
	--ELSEIF(stipetransaksi = 'retur') THEN
		--	DELETE FROM tbl_tagihandt WHERE tbl_tagihandt.iddetail NOT IN(SELECT tbl_ikdt.iddetail FROM tbl_ikdt);
	--END IF;
	RETURN dRes;
END
$$;


ALTER FUNCTION public.proses_tko_v3(siddetail character varying, skditem character varying, jml_new numeric, jml_old numeric, ssatuan character varying, skdsupel character varying, snota character varying, stipetransaksi character varying) OWNER TO sysi5adm;

--
-- Name: proseslap_ns(timestamp without time zone, timestamp without time zone, timestamp without time zone, timestamp without time zone, character varying, character varying, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION proseslap_ns(saawal timestamp without time zone, saakhir timestamp without time zone, pawal timestamp without time zone, pakhir timestamp without time zone, user_gen character varying, pmatauang character varying, prate numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$ 
	DECLARE sNoTrs VARCHAR(100);
	DECLARE sKodeAcc VARCHAR(30);
	DECLARE sKlp VARCHAR(5);
	DECLARE sMU VARCHAR(50);
	DECLARE sKodeLabaTahanTB VARCHAR(50);
	
	DECLARE dRate NUMERIC;
	
	DECLARE resDebet NUMERIC;
	DECLARE resKredit NUMERIC;	
	DECLARE dDebet NUMERIC;
	DECLARE dKredit NUMERIC;
	DECLARE dSaldo NUMERIC;

	DECLARE dLabaTahanTB NUMERIC;
	
	DECLARE icnt INTEGER;
	
	
	-- CEK SALDO AWAL TAHUN --
	DECLARE curTrSA CURSOR FOR 

	SELECT kodeacc, kelompok, sum(debet), sum(kredit) FROM (
	SELECT 
	  tbl_acc_sa.kodeacc, tbl_perkiraan.kelompok,	  	 
	  sum(acc_posisi_nc_debet(hitungrate(tbl_acc_sa.matauang, tbl_acc_sa.rate, tbl_acc_sa.jumlah, pdesdigit),tbl_perkiraan.kelompok)) AS debet,
	  sum(acc_posisi_nc_kredit(hitungrate(tbl_acc_sa.matauang, tbl_acc_sa.rate, tbl_acc_sa.jumlah, pdesdigit),tbl_perkiraan.kelompok)) AS kredit	  
	FROM
	  tbl_acc_sa
	  INNER JOIN tbl_perkiraan ON (tbl_acc_sa.kodeacc = tbl_perkiraan.kodeacc)
	WHERE (tbl_perkiraan.kelompok IN ('1','2','3')) AND (tbl_acc_sa.tanggal BETWEEN saawal AND pakhir)
	GROUP BY tbl_acc_sa.kodeacc, tbl_perkiraan.kelompok

	UNION ALL

	-- CEK SALDO AWAL JURNAL AKTIVA DAN MODAL --
	SELECT 
	  tbl_accjurnal.kodeacc, tbl_perkiraan.kelompok,	  	
	  sum(tbl_accjurnal.debet) AS Debet,
	  SUM(tbl_accjurnal.kredit) AS Kredit
	FROM
	  tbl_accjurnal
	  INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc)
	WHERE (tbl_perkiraan.kelompok IN ('1','2','3')) AND (tbl_accjurnal.tanggal BETWEEN saawal AND saakhir)
	GROUP BY tbl_accjurnal.kodeacc, tbl_perkiraan.kelompok

	) AS tmp_sa
	GROUP BY kodeacc, kelompok
	ORDER BY kodeacc;

	-- CEK SALDO AWAL PENDAPATAN --
	DECLARE curTrSAPendapatan CURSOR FOR 
	SELECT 
	  --tbl_accjurnal.kodeacc, tbl_perkiraan.kelompok,	  	
	  sum(tbl_accjurnal.debet) AS Debet,
	  SUM(tbl_accjurnal.kredit) AS Kredit
	FROM
	  tbl_accjurnal
	  INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc)
	WHERE (tbl_perkiraan.kelompok IN ('4','7')) AND (tbl_accjurnal.tanggal BETWEEN saawal AND saakhir);
	--GROUP BY tbl_accjurnal.kodeacc, tbl_perkiraan.kelompok;

	-- CEK SALDO AWAL BIAYA --
	DECLARE curTrSAPBiaya CURSOR FOR 
	SELECT 
	  --tbl_accjurnal.kodeacc, tbl_perkiraan.kelompok,	  	
	  sum(tbl_accjurnal.debet) AS Debet,
	  SUM(tbl_accjurnal.kredit) AS Kredit
	FROM
	  tbl_accjurnal
	  INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc)
	WHERE (tbl_perkiraan.kelompok IN ('5', '6', '8')) AND (tbl_accjurnal.tanggal BETWEEN saawal AND saakhir);
	--GROUP BY tbl_accjurnal.kodeacc, tbl_perkiraan.kelompok;

	
	-- JURNAL PADA PERIODE --
	DECLARE curTrJUR CURSOR FOR 
	SELECT 
	  tbl_accjurnal.kodeacc, tbl_perkiraan.kelompok,	  	
	  sum(tbl_accjurnal.debet) AS Debet,
	  SUM(tbl_accjurnal.kredit) AS Kredit
	FROM
	  tbl_accjurnal
	  INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc)
	WHERE (tbl_accjurnal.tanggal BETWEEN pawal AND pakhir) AND (jenis = 'Jurnal')
	GROUP BY tbl_accjurnal.kodeacc, tbl_perkiraan.kelompok;


	-- JURNAL PENYESUAIAN PADA PERIODE --
	DECLARE curTrJURPN CURSOR FOR 
	SELECT 
	  tbl_accjurnal.kodeacc, tbl_perkiraan.kelompok,	  	
	  sum(tbl_accjurnal.debet) AS Debet,
	  SUM(tbl_accjurnal.kredit) AS Kredit
	FROM
	  tbl_accjurnal
	  INNER JOIN tbl_perkiraan ON (tbl_accjurnal.kodeacc = tbl_perkiraan.kodeacc)
	WHERE (tbl_accjurnal.tanggal BETWEEN pawal AND pakhir) AND (jenis = 'Penyesuaian')
	GROUP BY tbl_accjurnal.kodeacc, tbl_perkiraan.kelompok;

	-- Proses NS --
	DECLARE curNS CURSOR FOR 
	SELECT kodeacc, SUM(rdebet) AS debet, SUM(rkredit) AS kredit
	FROM tbl_acctmpns
	WHERE usergen = user_gen
	GROUP BY kodeacc
	ORDER BY kodeacc;
	
BEGIN


	
	icnt = 0;

	SELECT kodeacc INTO sKodeLabaTahanTB
	FROM tbl_perksetting WHERE accsetting = 'ACC_LABAJALAN';
	
	
	DELETE FROM tbl_acctmpns WHERE usergen = user_gen;


	-- REKAP SALDO AWAL --
	OPEN curTrSA;
	
	LOOP

		FETCH curTrSA INTO sKodeAcc, sKlp, dDebet, dKredit;
		
		EXIT WHEN NOT FOUND;

		dSaldo = 0;
		resDebet = 0;
		resKredit = 0;
		

		dDebet = COALESCE(dDebet, 0);
		dKredit= COALESCE(dKredit, 0);

		dSaldo = ABS(dDebet - dKredit);
		
		IF (dDebet > dKredit) THEN
			resDebet = dSaldo;
			resKredit = 0;
		ELSEIF (dDebet < dKredit) THEN
			resDebet = 0;
			resKredit = dSaldo;
		END IF;

		
		INSERT INTO tbl_acctmpns(kodeacc, kelompok, rdebet, rkredit, usergen) 
		VALUES(sKodeAcc, sKlp, resDebet, resKredit, user_gen);
		

	END LOOP;

	CLOSE curTrSA;


	-- REKAP SALDO AWAL PENDAPATAN UNTUK MENCARI LABA --
	dSaldo = 0;
	OPEN curTrSAPendapatan;
	
	LOOP

		dDebet = 0; dKredit = 0;
		
		FETCH curTrSAPendapatan INTO dDebet, dKredit; --sKodeAcc, sKlp, dDebet, dKredit;
		
		EXIT WHEN NOT FOUND;

		dDebet = COALESCE(dDebet, 0);
		dKredit= COALESCE(dKredit, 0);

		dSaldo = dKredit - dDebet;
		
		--dSaldo = acc_posisisaldo(dDebet, dKredit, dSaldo, sKlp);
				

	END LOOP;

	CLOSE curTrSAPendapatan;

	dLabaTahanTB = dSaldo;

	-- REKAP SALDO AWAL BIAYA UNTUK MENCARI LABA --
	dSaldo = 0;
	OPEN  curTrSAPBiaya;
	
	LOOP

		dDebet = 0; dKredit = 0;
		
		FETCH curTrSAPBiaya INTO dDebet, dKredit; --sKodeAcc, sKlp, dDebet, dKredit;
		
		EXIT WHEN NOT FOUND;
		
		-- tambah 11.9.12
		-- error jika tidak ada hpp
		-- 

		dDebet = COALESCE(dDebet, 0);
		dKredit= COALESCE(dKredit, 0);
		
		dSaldo = dDebet - dKredit;

		--dSaldo = acc_posisisaldo(dDebet, dKredit, dSaldo, sKlp);
				

	END LOOP;

	CLOSE curTrSAPBiaya;


	-- HITUNG LABA DENGAN MENGURANGI HASIL PENDAPATAN DENGAN BIAYA --
	
	dLabaTahanTB = dLabaTahanTB - dSaldo;

	IF (dLabaTahanTB <> 0) THEN

		IF (dLabaTahanTB < 0) THEN
			resDebet = abs(dLabaTahanTB);
			resKredit = 0;
		ELSEIF (dLabaTahanTB > 0) THEN
			resDebet = 0;
			resKredit = abs(dLabaTahanTB);
		END IF;

		--resDebet = acc_posisi_nc_debet(dLabaTahanTB, '3');
		--resKredit = acc_posisi_nc_kredit(dLabaTahanTB, '3');

		SELECT COUNT(kodeacc) INTO icnt
		FROM tbl_acctmpns
		WHERE (kodeacc = sKodeAcc) AND (usergen = user_gen);

		IF (icnt = 0) THEN
		
			INSERT INTO tbl_acctmpns(kodeacc, kelompok, rdebet, rkredit, usergen)  
			VALUES(sKodeLabaTahanTB, '3', resDebet, resKredit, user_gen) ;

		ELSE

			UPDATE tbl_acctmpns SET rdebet = rdebet + resDebet, rkredit = rkredit + resKredit, kelompok = '3'
			WHERE (kodeacc = sKodeLabaTahanTB) AND (usergen = user_gen);

		END IF;
		
	END IF;





	-- REKAP JURNAL --


	OPEN curTrJUR;
	
	LOOP

		FETCH curTrJUR INTO sKodeAcc, sKlp, dDebet, dKredit;
		
		EXIT WHEN NOT FOUND;

		dSaldo = 0;
		resDebet = 0;
		resKredit = 0;

		dDebet = COALESCE(dDebet, 0);
		dKredit= COALESCE(dKredit, 0);

		dSaldo = ABS(dDebet - dKredit);
		
		IF (dDebet > dKredit) THEN
			resDebet = dSaldo;
			resKredit = 0;
		ELSEIF (dDebet < dKredit) THEN
			resDebet = 0;
			resKredit = dSaldo;
		END IF;

		SELECT COUNT(kodeacc) INTO icnt
		FROM tbl_acctmpns
		WHERE (kodeacc = sKodeAcc) AND (usergen = user_gen);

		IF (icnt = 0) THEN
		
			INSERT INTO tbl_acctmpns(kodeacc, kelompok, rdebet, rkredit, usergen)  
			VALUES(sKodeAcc, sKlp, resDebet, resKredit, user_gen) ;

		ELSE

			UPDATE tbl_acctmpns SET rdebet = rdebet + resDebet, rkredit = rkredit + resKredit
			WHERE (kodeacc = sKodeAcc) AND (usergen = user_gen);

		END IF;

	END LOOP;

	CLOSE curTrJUR;

	-- REKAP NERACA SALDO --	
	OPEN curNS;
	
	LOOP

		FETCH curNS INTO sKodeAcc, dDebet, dKredit;
		
		EXIT WHEN NOT FOUND;

		dSaldo = 0;
		resDebet = 0;
		resKredit = 0;

		dDebet = COALESCE(dDebet, 0);
		dKredit= COALESCE(dKredit, 0);

		dSaldo = ABS(dDebet - dKredit);
		
		IF (dDebet > dKredit) THEN
			resDebet = dSaldo;
			resKredit = 0;
		ELSEIF (dDebet < dKredit) THEN
			resDebet = 0;
			resKredit = dSaldo;
		END IF;
		
		UPDATE tbl_acctmpns SET debet = resDebet, kredit = resKredit
		WHERE (kodeacc = sKodeAcc) AND (usergen = user_gen);


	END LOOP;

	CLOSE curNS;

	
	-- REKAP JURNAL PENYESUAIAN --

	OPEN curTrJURPN;
	
	LOOP

		FETCH curTrJURPN INTO sKodeAcc, sKlp, dDebet, dKredit;
		
		EXIT WHEN NOT FOUND;

		dSaldo = 0;
		resDebet = 0;
		resKredit = 0;

		dDebet = COALESCE(dDebet, 0);
		dKredit= COALESCE(dKredit, 0);

		dSaldo = ABS(dDebet - dKredit);
		
		IF (dDebet > dKredit) THEN
			resDebet = dSaldo;
			resKredit = 0;
		ELSEIF (dDebet < dKredit) THEN
			resDebet = 0;
			resKredit = dSaldo;
		END IF;

		SELECT COUNT(kodeacc) INTO icnt
		FROM tbl_acctmpns
		WHERE (kodeacc = sKodeAcc) AND (usergen = user_gen);

		IF (icnt = 0) THEN
		
			INSERT INTO tbl_acctmpns(kodeacc, kelompok, pdebet, pkredit, usergen)  
			VALUES(sKodeAcc, sKlp, resDebet, resKredit, user_gen) ;

		ELSE

			UPDATE tbl_acctmpns SET pdebet = pdebet + resDebet, pkredit = pkredit + resKredit
			WHERE (kodeacc = sKodeAcc) AND (usergen = user_gen);

		END IF;

	END LOOP;

	CLOSE curTrJURPN;


	-- UPDATE NS SETELAH PENYESUAIAN --

	UPDATE tbl_acctmpns SET tdebet = debet + pdebet, tkredit = kredit + pkredit
		WHERE (usergen = user_gen);


	-- UPDATE NS LR --

	UPDATE tbl_acctmpns SET lrdebet = tdebet, lrkredit = tkredit
		WHERE (usergen = user_gen) AND (kelompok IN ('4','5','6','7','8'));


	-- UPDATE NS LR --

	UPDATE tbl_acctmpns SET ndebet = tdebet, nkredit = tkredit
		WHERE (usergen = user_gen) AND (kelompok IN ('1','2','3'));


	
	RETURN icnt;
END;
$$;


ALTER FUNCTION public.proseslap_ns(saawal timestamp without time zone, saakhir timestamp without time zone, pawal timestamp without time zone, pakhir timestamp without time zone, user_gen character varying, pmatauang character varying, prate numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: seleksiumurkredit(numeric, numeric, numeric, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION seleksiumurkredit(dari numeric, sampai numeric, umur numeric, nilai numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
    DECLARE dres NUMERIC;
BEGIN

	dres = 0;

	IF (umur >= dari AND umur <= sampai) THEN
		dres = nilai;
	ELSEIF (dari = 0 AND sampai = 0) THEN
		IF (umur <= dari) THEN
			dres = nilai;
		END IF;
	ELSEIF (dari = sampai AND umur > dari) THEN
		dres = nilai;
	ELSE
		dres = 0;
	END IF;
	
	RETURN dres;

END;
$$;


ALTER FUNCTION public.seleksiumurkredit(dari numeric, sampai numeric, umur numeric, nilai numeric) OWNER TO sysi5adm;

--
-- Name: serialdetailhapus_tdetail(character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION serialdetailhapus_tdetail(snotrs character varying, siddetail character varying, stipe character varying, sstsada character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  recData   RECORD;
DECLARE sNoTrans VARCHAR(50);
DECLARE sKantor VARCHAR(50);
DECLARE dHarga NUMERIC;

BEGIN

	-- rev by cok -- 11/6/2015 -- penghematan query --
	-- 21-6-17

	-- rev by cok -- 11/6/2015 -- penghematan query --

	FOR recData IN (

		SELECT NoSerial, Tipe, KodeItem, Harga, 
		SerialIDDetail, SerialTipe, origin_tipe, origin_iddt FROM tbl_itemserialdt 
		WHERE (NoTransaksi = SNoTrs) AND (IDDetail = SIDDetail)

	) LOOP
		
		SELECT NoTransaksi, KodeKantor, Harga INTO sNoTrans, sKantor, dHarga
		FROM tbl_itemserialdt WHERE (NoSerial = recData.NoSerial) AND (IDDetail = recData.SerialIDDetail);

		--RAISE 'Cek = %, kantor = %, sid = %' , recData.SerialIDDetail, sKantor, SIDDetail;
		INSERT INTO tbl_itemserial(NoSerial, IDDetail, NoTransaksi, Tipe, 
		KodeItem, KodeKantor, Harga, origin_tipe, origin_iddt ) 
		VALUES(recData.NoSerial, recData.SerialIDDetail, sNoTrans, recData.SerialTipe, 
		recData.KodeItem, sKantor, dHarga, recData.origin_tipe, recData.origin_iddt ); 

	END LOOP;

	DELETE FROM tbl_itemserialdt WHERE (NoTransaksi = SNoTrs) AND (IDDetail = SIDDetail);    
            
	RETURN 0;
     

	
END;

 $$;


ALTER FUNCTION public.serialdetailhapus_tdetail(snotrs character varying, siddetail character varying, stipe character varying, sstsada character varying) OWNER TO sysi5adm;

--
-- Name: serialdetailhapus_tdetail(character varying, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION serialdetailhapus_tdetail(snotrs character varying, sserial character varying, siddetail character varying, stipe character varying, sstsada character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  recData   RECORD;
DECLARE sNoTrans VARCHAR(50);
DECLARE sKantor VARCHAR(50);
DECLARE dHarga NUMERIC;

BEGIN

	-- rev by cok -- 11/6/2015 -- penghematan query --
	-- 21-6-17

	-- rev by cok -- 11/6/2015 -- penghematan query --

	FOR recData IN (

		SELECT NoSerial, Tipe, KodeItem, Harga, KodeKantor, NoTransaksi,
		SerialIDDetail, SerialTipe, origin_tipe, origin_iddt FROM tbl_itemserialdt 
		WHERE  (NoSerial = sserial) AND (NoTransaksi = snotrs) AND (IDDetail = siddetail)

	) LOOP
		
		
		INSERT INTO tbl_itemserial(NoSerial, IDDetail, NoTransaksi, Tipe, dateupd,
		KodeItem, KodeKantor, Harga, origin_tipe, origin_iddt) 

		VALUES(recData.NoSerial, recData.SerialIDDetail, recData.NoTransaksi, recData.SerialTipe, now(),
		recData.KodeItem, recData.KodeKantor, recData.Harga, recData.origin_tipe, recData.origin_iddt); 
		
		

	END LOOP;

	DELETE FROM tbl_itemserialdt WHERE (NoSerial = sserial) AND (NoTransaksi = snotrs) AND (IDDetail = siddetail);    
            
	RETURN 0;
     

	
END;

 $$;


ALTER FUNCTION public.serialdetailhapus_tdetail(snotrs character varying, sserial character varying, siddetail character varying, stipe character varying, sstsada character varying) OWNER TO sysi5adm;

--
-- Name: serialdetailhapus_tdetail_kotag(character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION serialdetailhapus_tdetail_kotag(snotrs character varying, siddetail character varying, stipe character varying, sstsada character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  recData   RECORD;
DECLARE sNoTrans VARCHAR(50);
DECLARE sKantor VARCHAR(50);
DECLARE dHarga NUMERIC;
BEGIN

	FOR recData IN (
		SELECT NoSerial, IDDetailTrs, Tipe, KodeItem FROM tbl_itemserial_kotag WHERE (NoTransaksi = SNoTrs) AND (IDDetail = SIDDetail)
	) LOOP	
		UPDATE tbl_itemserialdt SET statuskotag = 'N' WHERE (NoSerial = recData.NoSerial) AND (IDDetail = recData.IDDetailTrs);		
	END LOOP;

	DELETE FROM tbl_itemserial_kotag WHERE (NoTransaksi = SNoTrs) AND (IDDetail = SIDDetail);
		    			  
    RETURN 0;

END;



 $$;


ALTER FUNCTION public.serialdetailhapus_tdetail_kotag(snotrs character varying, siddetail character varying, stipe character varying, sstsada character varying) OWNER TO sysi5adm;

--
-- Name: serialdetailhapus_tdetail_op(character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION serialdetailhapus_tdetail_op(snotrs character varying, siddetail character varying, stipe character varying, sstsada character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  recData   RECORD;
DECLARE sNoTrans VARCHAR(50);
DECLARE sKantor VARCHAR(50);
DECLARE dHarga NUMERIC;

BEGIN
	-- rev by cok -- 11/6/2015 -- penghematan query --
	-- cok : ada dipakai --
	FOR recData IN (

		SELECT NoSerial, SerialIDDetail, SerialTipe, KodeItem, KodeKantor, Harga, origin_tipe, origin_iddt 
		FROM tbl_itemserialdt WHERE (NoTransaksi = SNoTrs) AND (IDDetail = SIDDetail)

	) LOOP	
	
		INSERT INTO tbl_itemserial(NoSerial, IDDetail, NoTransaksi, Tipe, KodeItem, KodeKantor, Harga, origin_tipe, origin_iddt ) 
		VALUES(recData.NoSerial, recData.SerialIDDetail, sNoTrans, recData.SerialTipe, recData.KodeItem, recData.KodeKantor, recData.Harga, recData.origin_tipe, recData.origin_iddt  ); 

	END LOOP;


	DELETE FROM tbl_itemserialdt WHERE (NoTransaksi = SNoTrs) AND (IDDetail = SIDDetail);    
            
	RETURN 0;
     
END;

 $$;


ALTER FUNCTION public.serialdetailhapus_tdetail_op(snotrs character varying, siddetail character varying, stipe character varying, sstsada character varying) OWNER TO sysi5adm;

--
-- Name: serialdetailhapus_tdetail_tkt(character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION serialdetailhapus_tdetail_tkt(snotrs character varying, siddetail character varying, stipe character varying, sstsada character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  recData   RECORD;
DECLARE sNoTrans VARCHAR(50);
DECLARE sKantor VARCHAR(50);
DECLARE dHarga NUMERIC;

BEGIN

	-- rev by cok -- 11/6/2015 -- penghematan query --
	-- 21-6-17

	-- rev by cok -- 11/6/2015 -- penghematan query --

	FOR recData IN (

		SELECT NoSerial, Tipe, KodeItem, Harga, KodeKantor, 
		SerialIDDetail, SerialTipe, origin_tipe, origin_iddt FROM tbl_itemserialdt 
		WHERE (NoTransaksi = SNoTrs) AND (IDDetail = SIDDetail)

	) LOOP
		
		SELECT NoTransaksi, KodeKantor, Harga INTO sNoTrans, sKantor, dHarga
		FROM tbl_itemserialdt WHERE (NoSerial = recData.NoSerial) AND (IDDetail = recData.SerialIDDetail);

		-- RAISE 'Cek = %, kantor = %, sid = %' , recData.SerialIDDetail, sKantor, SIDDetail;
		INSERT INTO tbl_itemserial(NoSerial, IDDetail, NoTransaksi, Tipe, 
		KodeItem, KodeKantor, Harga, origin_tipe, origin_iddt ) 
		VALUES(recData.NoSerial, recData.SerialIDDetail, sNoTrans, recData.SerialTipe, 
		recData.KodeItem, recData.KodeKantor, dHarga, recData.origin_tipe, recData.origin_iddt ); 

	END LOOP;

	DELETE FROM tbl_itemserialdt WHERE (NoTransaksi = SNoTrs) AND (IDDetail = SIDDetail);    
            
	RETURN 0;
     

	
END;

 $$;


ALTER FUNCTION public.serialdetailhapus_tdetail_tkt(snotrs character varying, siddetail character varying, stipe character varying, sstsada character varying) OWNER TO sysi5adm;

--
-- Name: serialdetailhapus_tdetail_trf(character varying, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION serialdetailhapus_tdetail_trf(snotrs character varying, sserial character varying, siddetail character varying, stipe character varying, sstsada character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  recData   RECORD;
DECLARE sNoTrans VARCHAR(50);
DECLARE sKantor VARCHAR(50);
DECLARE dHarga NUMERIC;
DECLARE sSerialIDDetail VARCHAR(50);


BEGIN

	-- rev by cok -- 11/6/2015 -- penghematan query --
	-- 21-6-17

	-- rev by cok -- 11/6/2015 -- penghematan query --

	FOR recData IN (

		SELECT NoSerial, Tipe, KodeItem, Harga, KodeKantor, NoTransaksi,
		SerialIDDetail, SerialTipe, origin_tipe, origin_iddt FROM tbl_itemserialdt 
		WHERE  (NoSerial = sserial) AND (NoTransaksi = snotrs) AND (IDDetail = siddetail)

	) LOOP
		--add yana 30-04-19
		SELECT notransaksi INTO sNoTrans 
		FROM tbl_itemserialdt WHERE (NoSerial = recData.NoSerial) AND (IDDetail = recData.SerialIDDetail);
		
		INSERT INTO tbl_itemserial(NoSerial, IDDetail, NoTransaksi, Tipe, dateupd,
		KodeItem, KodeKantor, Harga, origin_tipe, origin_iddt) 

		VALUES(recData.NoSerial, recData.SerialIDDetail, sNoTrans, recData.SerialTipe, now(),
		recData.KodeItem, recData.KodeKantor, recData.Harga, recData.SerialTipe, recData.SerialIDDetail); 
		
	END LOOP;

	DELETE FROM tbl_itemserialdt WHERE (NoSerial = sserial) AND (NoTransaksi = snotrs) AND (IDDetail = siddetail);    
            
	RETURN 0;
     

	
END;

 $$;


ALTER FUNCTION public.serialdetailhapus_tdetail_trf(snotrs character varying, sserial character varying, siddetail character varying, stipe character varying, sstsada character varying) OWNER TO sysi5adm;

--
-- Name: serialdetailhapus_theader(character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION serialdetailhapus_theader(snotrs character varying, stipe character varying, sstsada character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  recData   RECORD;
DECLARE sNoTrans VARCHAR(50);
DECLARE sKantor VARCHAR(50);
DECLARE dHarga NUMERIC;
DECLARE sOriginTipe VARCHAR(20);
DECLARE sOriginIddt VARCHAR(150);

BEGIN
	-- fungsi : untuk mengembalikan serial dengan yang sudah transaksi ke tblitemserial.
	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
	-- cok. 21.06.2017
	-- fungsi dikembalikan bug sebelumnya pada transfer, jika edit transfer maka record hilang pada tbl_item_im
	
	FOR recData IN (

		SELECT NoSerial, IDDetail, Tipe, KodeItem, KodeKantor, Harga,
		origin_tipe, origin_iddt, SerialIDDetail, SerialTipe, NoTransaksi
		FROM tbl_itemserialdt WHERE (NoTransaksi = SNoTrs)
	) LOOP	

		-- cari no data sumber --
	    
		SELECT NoTransaksi INTO sNoTrans
		FROM tbl_itemserialdt WHERE (NoSerial = recData.NoSerial) AND (IDDetail = recData.SerialIDDetail);
		BEGIN
			IF (recData.SerialTipe <> 'TR') THEN

				INSERT INTO tbl_itemserial(NoSerial, IDDetail, NoTransaksi, Tipe, dateupd, 
				KodeItem, KodeKantor, Harga, origin_tipe, origin_iddt) 

				VALUES(recData.NoSerial, recData.SerialIDDetail, sNoTrans, recData.SerialTipe, now(),
				recData.KodeItem, recData.KodeKantor, recData.Harga, recData.origin_tipe, recData.origin_iddt); 

			ELSE

				INSERT INTO tbl_itemserial(NoSerial, IDDetail, NoTransaksi, Tipe, dateupd, 
				KodeItem, KodeKantor, Harga, origin_tipe, origin_iddt ) 

				VALUES(recData.NoSerial, recData.SerialIDDetail, sNoTrans, recData.SerialTipe, now(),
				recData.KodeItem, recData.KodeKantor, recData.Harga, recData.SerialTipe, recData.SerialIDDetail ); 

			END IF;

		EXCEPTION
			WHEN unique_violation THEN
				RAISE 'Maaf Stok Item : % tidak dapat diubah karena telah terjadi transaksi masuk / retur beli. ' , recData.KodeItem;
		END;

	END LOOP;
    
       	DELETE FROM tbl_itemserialdt WHERE (NoTransaksi = SNoTrs);  
                   
    	RETURN 0;
END;

$$;


ALTER FUNCTION public.serialdetailhapus_theader(snotrs character varying, stipe character varying, sstsada character varying) OWNER TO sysi5adm;

--
-- Name: serialdetailhapus_theader_kotag(character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION serialdetailhapus_theader_kotag(snotrs character varying, stipe character varying, sstsada character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  recData   RECORD;
DECLARE sNoTrans VARCHAR(50);
DECLARE sKantor VARCHAR(50);
DECLARE dHarga NUMERIC;

BEGIN
	
	-- cok 21-6-2017 -- ada di sistem --

	FOR recData IN (
		SELECT NoSerial, IDDetailTrs, Tipe, KodeItem FROM tbl_itemserial_kotag WHERE (NoTransaksi = SNoTrs)
	) LOOP	

		UPDATE tbl_itemserialdt SET statuskotag = 'N' WHERE (NoSerial = recData.NoSerial) AND (IDDetail = recData.IDDetailTrs);
	END LOOP;

	DELETE FROM tbl_itemserial_kotag WHERE (NoTransaksi = SNoTrs);

	RETURN 0;

END;

 $$;


ALTER FUNCTION public.serialdetailhapus_theader_kotag(snotrs character varying, stipe character varying, sstsada character varying) OWNER TO sysi5adm;

--
-- Name: serialdetailhapus_theader_trf(character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION serialdetailhapus_theader_trf(snotrs character varying, stipe character varying, sstsada character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

DECLARE  recData   RECORD;
DECLARE sNoTrans VARCHAR(50);
DECLARE sKantor VARCHAR(50);
DECLARE dHarga NUMERIC;
DECLARE sOriginTipe VARCHAR(20);
DECLARE sOriginIddt VARCHAR(150);

BEGIN
	-- fungsi : untuk mengembalikan serial dengan yang sudah transaksi ke tblitemserial.
	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
	-- cok. 21.06.2017
	-- fungsi dikembalikan bug sebelumnya pada transfer, jika edit transfer maka record hilang pada tbl_item_im

	
	FOR recData IN (

		SELECT NoSerial, IDDetail, Tipe, KodeItem, KodeKantor, Harga,
		origin_tipe, origin_iddt, SerialIDDetail, SerialTipe, NoTransaksi
		FROM tbl_itemserialdt WHERE (NoTransaksi = SNoTrs)
	) LOOP	

		-- cari no data sumber --
	    
		SELECT NoTransaksi INTO sNoTrans
		FROM tbl_itemserialdt WHERE (NoSerial = recData.NoSerial) AND (IDDetail = recData.SerialIDDetail);

		INSERT INTO tbl_itemserial(NoSerial, IDDetail, NoTransaksi, Tipe, dateupd, 
		KodeItem, KodeKantor, Harga, origin_tipe, origin_iddt) 

		VALUES(recData.NoSerial, recData.SerialIDDetail, sNoTrans, recData.SerialTipe, now(),
		recData.KodeItem, recData.KodeKantor, recData.Harga, recData.SerialTipe, recData.SerialIDDetail); 

	END LOOP;
    
       	DELETE FROM tbl_itemserialdt WHERE (NoTransaksi = SNoTrs);  
                   
    	RETURN 0;
END;

$$;


ALTER FUNCTION public.serialdetailhapus_theader_trf(snotrs character varying, stipe character varying, sstsada character varying) OWNER TO sysi5adm;

--
-- Name: serialdetailtambah(character varying, character varying, character varying, character varying, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION serialdetailtambah(snoserial character varying, setiddetail character varying, setiddetailrakit character varying, setidtrsretur character varying, setnotrs character varying, stipe character varying, sstsada character varying, skodeitem character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

	DECLARE cntser INTEGER;
	DECLARE cntserdet INTEGER;
	DECLARE ires INT;
	DECLARE sDtRakit VARCHAR(150);

	DECLARE sSerialTipe VARCHAR(20);
	DECLARE sSerialNotrans VARCHAR(50);
	DECLARE sSerialIDDetail VARCHAR(150);
	DECLARE sKantor VARCHAR(50);
	DECLARE dHarga NUMERIC;

	DECLARE sOriginTipe VARCHAR(20);
	DECLARE sOriginIddt VARCHAR(150);



BEGIN

	-- menghapus serial yang keluar.
	-- dipakai pada modul item trs keluar

	-- by ugi. 17.01.17 - 24.01.17
	-- update jika item di transfer --
	-- cok 21-06-2017
	-- penghematan query pada select data yang sama berkali-kali --
	
	sDtRakit = SetIDDetailRakit;
	IF (SetIDDetailRakit = '') THEN
		sDtRakit = null;
	END IF;

	SELECT COUNT(NoSerial) INTO cntser
	FROM tbl_itemserial WHERE (NoSerial = SNoSerial);

	SELECT Tipe, IDDetail, KodeKantor, origin_tipe, origin_iddt, Harga
	INTO sSerialTipe, sSerialIDDetail, sKantor, sOriginTipe, sOriginIddt, dHarga
	FROM tbl_itemserial WHERE (NoSerial = SNoSerial); 

	
	IF cntser > 0 THEN       
     
	
		IF (stipe = 'TR') THEN

			

			INSERT INTO tbl_itemserialdt(NoSerial, IDDetail, IDDetailRakitan, IDTrsRetur, NoTransaksi, Tipe, 
			KodeItem, SerialTipe, SerialIDDetail, KodeKantor, Harga, origin_tipe, origin_iddt) 
			
			VALUES(SNoSerial, SetIDDetail, sDtRakit, SetIDTrsRetur, SetNoTrs, sTipe, 
			sKodeItem, sSerialTipe, sSerialIDDetail, sKantor, dHarga, sTipe, SetIDDetail); 
			          
			DELETE FROM tbl_itemserial WHERE (NoSerial = SNoSerial);

			
			
		ELSE
		
			INSERT INTO tbl_itemserialdt(NoSerial, IDDetail, IDDetailRakitan, IDTrsRetur, NoTransaksi, Tipe, 
			KodeItem, SerialTipe, SerialIDDetail, KodeKantor, Harga, origin_tipe, origin_iddt) 
			
			VALUES(SNoSerial, SetIDDetail, sDtRakit, SetIDTrsRetur, SetNoTrs, sTipe, 
			sKodeItem, sSerialTipe, sSerialIDDetail, sKantor, dHarga, sOriginTipe, sOriginIddt); 
			          
			DELETE FROM tbl_itemserial WHERE (NoSerial = SNoSerial);

			
		
		END IF;
		
		ires = 0;					
        
	END IF;
     
	RETURN ires;
     
END;

 $$;


ALTER FUNCTION public.serialdetailtambah(snoserial character varying, setiddetail character varying, setiddetailrakit character varying, setidtrsretur character varying, setnotrs character varying, stipe character varying, sstsada character varying, skodeitem character varying) OWNER TO sysi5adm;

--
-- Name: serialdetailtambah_kotag(character varying, character varying, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION serialdetailtambah_kotag(snoserial character varying, setiddetail character varying, setnotrs character varying, stipe character varying, setnotrsjl character varying, skodeitem character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

	DECLARE cntser INTEGER;
	DECLARE cntserdet INTEGER;
	DECLARE ires INT;
	DECLARE sDtRakit VARCHAR(150);

	DECLARE sSerialTipe VARCHAR(20);
	DECLARE sSerialNotrans VARCHAR(50);
	DECLARE sSerialIDDetail VARCHAR(150);
	DECLARE sKantor VARCHAR(50);
	DECLARE dHarga NUMERIC;

BEGIN
	
	-- cok 21-06-2017
	-- merapikan query yang berkali-kali

	ires = 5;

	SELECT COUNT(NoSerial) INTO cntser
	FROM tbl_itemserialdt WHERE (NoSerial = SNoSerial) AND (NoTransaksi = SetNoTrsJl);


	SELECT Tipe,IDDetail,KodeKantor,Harga INTO sSerialTipe,sSerialIDDetail,sKantor,dHarga
	FROM tbl_itemserialdt WHERE (NoSerial = SNoSerial) AND (NoTransaksi = SetNoTrsJl);

	IF cntser > 0 THEN

		INSERT INTO tbl_itemserial_kotag(NoSerial, KodeItem, KodeKantor, Tipe, NoTransaksi, IDDetail, Harga, IDDetailTrs) 

		VALUES(SNoSerial, sKodeItem, sKantor, sSerialTipe, SetNoTrs, SetIDDetail, dHarga, sSerialIDDetail );           

		UPDATE tbl_itemserialdt SET statuskotag = 'Y'  WHERE (NoSerial = SNoSerial) AND (NoTransaksi = SetNoTrsJl);

		ires = 0;

	END IF;
	RETURN ires;
	
END;



 $$;


ALTER FUNCTION public.serialdetailtambah_kotag(snoserial character varying, setiddetail character varying, setnotrs character varying, stipe character varying, setnotrsjl character varying, skodeitem character varying) OWNER TO sysi5adm;

--
-- Name: serialdetailtambah_kotag_v2(character varying, character varying, character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION serialdetailtambah_kotag_v2(snoserial character varying, setiddetail character varying, setnotrs character varying, stipe character varying, setnotrsjl character varying, skodeitem character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$

	DECLARE cntser INTEGER;
	DECLARE cntserdet INTEGER;
	DECLARE ires INT;
	DECLARE sDtRakit VARCHAR(150);

	DECLARE sSerialTipe VARCHAR(20);
	DECLARE sSerialNotrans VARCHAR(50);
	DECLARE sSerialIDDetail VARCHAR(150);
	DECLARE sKantor VARCHAR(50);
	DECLARE dHarga NUMERIC;

BEGIN
	
	-- cok 21-06-2017
	-- merapikan query yang berkali-kali

	ires = 5;

	SELECT COUNT(NoSerial) INTO cntser
	FROM tbl_itemserialdt WHERE (NoSerial = SNoSerial) AND (NoTransaksi = SetNoTrsJl);


	SELECT Tipe,IDDetail,KodeKantor,Harga INTO sSerialTipe,sSerialIDDetail,sKantor,dHarga
	FROM tbl_itemserialdt WHERE (NoSerial = SNoSerial) AND (NoTransaksi = SetNoTrsJl);

	IF cntser > 0 THEN

		INSERT INTO tbl_itemserial_kotag(NoSerial, KodeItem, KodeKantor, Tipe, NoTransaksi, IDDetail, Harga, IDDetailTrs, NoTrsKonsinyasi) 

		VALUES(SNoSerial, sKodeItem, sKantor, sSerialTipe, SetNoTrs, SetIDDetail, dHarga, sSerialIDDetail, SetNoTrsJl);           

		UPDATE tbl_itemserialdt SET statuskotag = 'Y'  WHERE (NoSerial = SNoSerial) AND (NoTransaksi = SetNoTrsJl);

		ires = 0;

	END IF;
	RETURN ires;
	
END;



 $$;


ALTER FUNCTION public.serialdetailtambah_kotag_v2(snoserial character varying, setiddetail character varying, setnotrs character varying, stipe character varying, setnotrsjl character varying, skodeitem character varying) OWNER TO sysi5adm;

--
-- Name: serialupdate_referencetrs(character varying, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION serialupdate_referencetrs(pidetail character varying, pnoserial character varying, pkodeitem character varying, pnotrs character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE  
  dharga NUMERIC; 

BEGIN
	
	SELECT tbl_itemserial.harga INTO dharga 
	FROM tbl_itemserial 
	WHERE (tbl_itemserial.noserial = pnoserial) AND (tbl_itemserial.kodeitem = pkodeitem) AND (tbl_itemserial.iddetail = pidetail);

	--raise 'dharga %, iddetail %.', dharga, pidetail;
	
	UPDATE tbl_itemserialdt
	SET harga = dharga
	 WHERE (noserial = pnoserial) AND (serialiddetail = pidetail) AND (kodeitem = pkodeitem);

	UPDATE tbl_itemserialdt
	SET harga = dharga
	 WHERE (noserial = pnoserial) AND (origin_iddt = pidetail) AND (kodeitem = pkodeitem);
	
	RETURN dharga;
	
END;
$$;


ALTER FUNCTION public.serialupdate_referencetrs(pidetail character varying, pnoserial character varying, pkodeitem character varying, pnotrs character varying) OWNER TO sysi5adm;

--
-- Name: settipejualretur(character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION settipejualretur(tipe character varying) RETURNS character varying
    LANGUAGE plpgsql
    AS $$
DECLARE
   sret VARCHAR(50);
BEGIN

	-- 16.02.19 Tambah Tipe Transaksi Beda Cabang --
    sret = '';
    IF (tipe = 'JL' OR tipe = 'KSR' OR tipe = 'TRBCIMPJL' OR tipe = 'TRBCIMPKSR') THEN
	sret = 'Penjualan';
    ELSEIF (tipe = 'RJ' OR tipe = 'TRBCIMPRJ') THEN
	sret = 'Retur Penjualan';
    END IF;

    
    RETURN sret;
END;

 $$;


ALTER FUNCTION public.settipejualretur(tipe character varying) OWNER TO sysi5adm;

--
-- Name: translateconversi(character varying, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION translateconversi(pkodeitem character varying, ptotaldasar numeric, pdesdigit integer) RETURNS character varying
    LANGUAGE plpgsql
    AS $$
  DECLARE recData RECORD;
  DECLARE sread VARCHAR(200);
  DECLARE sRes VARCHAR(200);
  DECLARE dmod NUMERIC;
  DECLARE dsisa NUMERIC;
  DECLARE dkonv NUMERIC;
  DECLARE idiv INTEGER;
  DECLARE dnilaidasar NUMERIC;
  DECLARE formata VARCHAR(100);
BEGIN
  
  sRes = '';
  dsisa = ptotaldasar;
  dmod = 0;
  idiv = 0;
  dkonv = 0;
  dnilaidasar = 0;
  formata = '999D' || repeat('9', pdesdigit);

  IF (dsisa <> 0) THEN 
    FOR recData IN (

      SELECT tbl_itemsatuanjml.kodeitem, tbl_itemsatuanjml.satuan, tbl_itemsatuanjml.jumlahkonv, tbl_itemsatuanjml.tipe FROM tbl_itemsatuanjml
      WHERE (tbl_itemsatuanjml.kodeitem = pkodeitem)
      ORDER BY tbl_itemsatuanjml.jumlahkonv DESC

    ) LOOP
      dkonv = recData.jumlahkonv;
      

      IF (dkonv <> 0) THEN

        -- 08.09.2016 -- default round diset langsung menjadi 3 saja.
        idiv = floor(ROUND(dsisa / dkonv, 3)); -- round 3 saja, agar tidak salah bagi dari pengaturan.
        dnilaidasar = floor(ROUND(dsisa / dkonv, 3)); -- round 3 saja, agar tidak salah bagi dari pengaturan.
        
        IF (idiv <> 0) THEN
          -- dsisa = ptotaldasar % dkonv; -- di comment aja, buat bugs , entah knapa ada ini
					-- ini untuk perhitungan stok konversi agar sesuai hasilnya dengan stok satuan dasar
					dsisa = dsisa % dkonv;
          IF (recData.tipe = 'D') THEN
            sRes = sRes || dnilaidasar::varchar || ' ' || recData.satuan || '';
          ELSE        
            sRes = sRes || idiv::varchar || ' ' || recData.satuan || '; ';
          END IF;
        END IF;

      END IF;
      
    END LOOP;
  ELSE
    sRes = '0';
  END IF;

    sRes = trim(sRes);
    RETURN sRes ;
END;

 $$;


ALTER FUNCTION public.translateconversi(pkodeitem character varying, ptotaldasar numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: trg_update_hpp(); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION trg_update_hpp() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE 
	ik_id VARCHAR;
	recData   RECORD;
BEGIN

	-- cok update 06-04-2018 --
	-- hanya untuk update harga dasar --
	-- selain itu tidak di eksekusi --
	
	IF (NEW.hargadasar <> OLD.hargadasar) THEN
	
    
		UPDATE tbl_item_ik SET hargadasar = NEW.hargadasar
		WHERE (iddetailim = OLD.iddetail) AND (kodeitem = OLD.kodeitem);

		UPDATE tbl_item_imret SET hargadasar = NEW.hargadasar
		WHERE (iddetailim = OLD.iddetail) AND (kodeitem = OLD.kodeitem);

		UPDATE tbl_itemserial SET harga = NEW.hargadasar
		WHERE (iddetail = OLD.iddetailtrs) AND (kodeitem = OLD.kodeitem);

		UPDATE tbl_itemserialdt SET harga = NEW.hargadasar
		WHERE (iddetail = OLD.iddetailtrs) AND (kodeitem = OLD.kodeitem);

		UPDATE tbl_itemserialdt SET harga = NEW.hargadasar
		WHERE (serialiddetail = OLD.iddetailtrs) AND (kodeitem = OLD.kodeitem);


		FOR recData IN (

		    SELECT iddetail, iddetailtrs FROM tbl_item_ik
		    WHERE (iddetailim = OLD.iddetail)

		) LOOP	

		  
		    --update hargadasar RJ by ugi 18.02.17
			
		    UPDATE tbl_itemserialdt SET harga = NEW.hargadasar
		    WHERE (idtrsretur = recData.iddetailtrs) AND (kodeitem = OLD.kodeitem); --update hargadasar RJ

		    UPDATE tbl_itemserialdt SET harga = NEW.hargadasar
		    WHERE (iddetail = recData.iddetailtrs) AND (kodeitem = OLD.kodeitem); --update hargadasar KO
		    
		    UPDATE tbl_item_ikret SET hargadasar = NEW.hargadasar
		    WHERE (iddetailik = recData.iddetail) AND (kodeitem = OLD.kodeitem);

		    UPDATE tbl_item_ikko SET hargadasar = NEW.hargadasar
		    WHERE (iddetailik = recData.iddetail) AND (kodeitem = OLD.kodeitem);

		   

		END LOOP;


		-- 2017/02/14
		UPDATE tbl_item_im SET hargadasar = NEW.hargadasar
		WHERE (origin_iddt = OLD.iddetail);


		-- yang belum --
		-- tbl_itemserial_kotag
		-- tbl_itemserialmanage  
	END IF;
	
	RETURN NEW;

END;
$$;


ALTER FUNCTION public.trg_update_hpp() OWNER TO sysi5adm;

--
-- Name: trg_update_ikhd_notrs(); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION trg_update_ikhd_notrs() RETURNS trigger
    LANGUAGE plpgsql
    AS $$

DECLARE 

  ik_id VARCHAR;

BEGIN


  IF (OLD.notransaksi <> NEW.notransaksi) THEN -- CEK DULU JIKA TIDAK SAMA BARU UPDATE 2023-01-07

    UPDATE tbl_byrpiutangdt 
    SET notrsmasuk = NEW.notransaksi
    WHERE notrsmasuk = OLD.notransaksi AND
    tipe IN ('JL','KSR','TRBCIMPJL','TRBCIMPKSR');

    
    UPDATE tbl_byrkomisislsdt 
    SET notrsmasuk = NEW.notransaksi
    WHERE notrsmasuk = OLD.notransaksi AND
    tipe IN ('JL','KSR','TRBCIMPJL','TRBCIMPKSR');
    

    UPDATE tbl_itemserialdt 
    SET notransaksi = NEW.notransaksi
    WHERE notransaksi = OLD.notransaksi AND
    tipe IN ('JL','KSR','TRBCIMPJL','TRBCIMPKSR');

    UPDATE tbl_ikdt
    SET notrsretur = NEW.notransaksi
    WHERE notrsretur = OLD.notransaksi;

  END IF;
    

  RETURN NEW;



END;

$$;


ALTER FUNCTION public.trg_update_ikhd_notrs() OWNER TO sysi5adm;

--
-- Name: trg_update_imhd_notrs(); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION trg_update_imhd_notrs() RETURNS trigger
    LANGUAGE plpgsql
    AS $$

DECLARE 

	ik_id VARCHAR;

BEGIN

	IF (OLD.notransaksi <> NEW.notransaksi) THEN -- CEK DULU JIKA TIDAK SAMA BARU UPDATE 2023-01-07

		UPDATE tbl_byrhutangdt 

		SET notrsmasuk = NEW.notransaksi

		WHERE notrsmasuk = OLD.notransaksi AND

		tipe IN ('BL','TRBCIMPBL');

		UPDATE tbl_itemserialdt 
		SET notransaksi = NEW.notransaksi
		WHERE notransaksi = OLD.notransaksi AND
		tipe IN ('BL','TRBCIMPBL');

		UPDATE tbl_imdt
		SET notrsretur = NEW.notransaksi
		WHERE notrsretur = OLD.notransaksi;

	END IF;

	RETURN NEW;



END;

$$;


ALTER FUNCTION public.trg_update_imhd_notrs() OWNER TO sysi5adm;

--
-- Name: trg_update_tkthd_notrs(); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION trg_update_tkthd_notrs() RETURNS trigger
    LANGUAGE plpgsql
    AS $$

DECLARE 

	ik_id VARCHAR;

BEGIN

	IF (OLD.notransaksi <> NEW.notransaksi) THEN -- CEK DULU JIKA TIDAK SAMA BARU UPDATE 2023-01-07

		UPDATE tbl_byrpiutangdt 
		SET notrsmasuk = NEW.notransaksi
		WHERE notrsmasuk = OLD.notransaksi AND
		tipe IN ('TKT', 'TRBCIMPTKT');

		
		UPDATE tbl_byrkomisislsdt 
		SET notrsmasuk = NEW.notransaksi
		WHERE notrsmasuk = OLD.notransaksi AND
		tipe IN ('TKT', 'TRBCIMPTKT');

		UPDATE tbl_itemserialdt 
		SET notransaksi = NEW.notransaksi
		WHERE notransaksi = OLD.notransaksi AND
		tipe IN ('TKT', 'TRBCIMPTKT');

	END IF;
	
	RETURN NEW;



END;

$$;


ALTER FUNCTION public.trg_update_tkthd_notrs() OWNER TO sysi5adm;

--
-- Name: upd_hargapokok(character varying, character varying, numeric, integer); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION upd_hargapokok(pkodeitem character varying, psatuan character varying, phargaupdate numeric, pdesdigit integer) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
  iRet INT;
  dDasar NUMERIC;
BEGIN

	iRet = 0;
	SELECT (phargaupdate / CASE WHEN tbl_itemsatuanjml.jumlahkonv=0 THEN 1 ELSE tbl_itemsatuanjml.jumlahkonv END) INTO dDasar
	FROM tbl_itemsatuanjml WHERE (kodeitem = pkodeitem) AND (satuan = psatuan);
    
	dDasar = ROUND(dDasar, pdesdigit);

	UPDATE tbl_itemsatuanjml SET hargapokok = dDasar * jumlahkonv
	WHERE kodeitem = pkodeitem;

	UPDATE tbl_item SET hargapokok = dDasar WHERE (kodeitem = pkodeitem) ;

	RETURN iRet;
	
END;

 $$;


ALTER FUNCTION public.upd_hargapokok(pkodeitem character varying, psatuan character varying, phargaupdate numeric, pdesdigit integer) OWNER TO sysi5adm;

--
-- Name: upd_hargapokok_v2(character varying, character varying, numeric, integer, boolean); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION upd_hargapokok_v2(pkodeitem character varying, psatuan character varying, phargaupdate numeric, pdesdigit integer, psavehj boolean) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
  iRet INT;
  dDasar NUMERIC;
BEGIN

	iRet = 0;
	SELECT (phargaupdate / CASE WHEN tbl_itemsatuanjml.jumlahkonv=0 THEN 1 ELSE tbl_itemsatuanjml.jumlahkonv END) INTO dDasar
	FROM tbl_itemsatuanjml WHERE (kodeitem = pkodeitem) AND (satuan = psatuan);
    
	dDasar = ROUND(dDasar, pdesdigit);

	UPDATE tbl_itemsatuanjml SET hargapokok = dDasar * jumlahkonv
	WHERE kodeitem = pkodeitem ;

	UPDATE tbl_item SET hargapokok = dDasar WHERE (kodeitem = pkodeitem);

	-- add dwita (01/08/18) 
	-- hitung harga jual berdasarkan persentase 
	if(psavehj = true) THEN 
		
		UPDATE tbl_item SET hargajual1 = (hargapokok  + (hargapokok * prhargajual1 / 100 ))
		WHERE (kodeitem = pkodeitem) AND (satuan = psatuan);

		
		UPDATE tbl_itemhj set hargajual =  tbl_query_stok.hargajual 
		FROM(
			SELECT (tbl_itemsatuanjml.hargapokok + (tbl_itemsatuanjml.hargapokok  * tbl_itemhj.prosentase / 100)) As hargajual, 
			tbl_itemhj.satuan, tbl_itemhj.kodeitem, tbl_itemhj.level, tbl_itemhj.jmlsampai
			FROM tbl_itemsatuanjml 
			INNER JOIN tbl_itemhj ON (tbl_itemhj.kodeitem = tbl_itemsatuanjml.kodeitem)
			WHERE tbl_itemsatuanjml.kodeitem IN(tbl_itemhj.kodeitem) and tbl_itemsatuanjml.satuan IN(tbl_itemhj.satuan)
		) As tbl_query_stok 
			WHERE tbl_query_stok.kodeitem in(tbl_itemhj.kodeitem) 
			AND tbl_query_stok.satuan IN(tbl_itemhj.satuan) 
			AND tbl_query_stok.level IN(tbl_itemhj.level)
			AND tbl_query_stok.jmlsampai IN(tbl_itemhj.jmlsampai)
			AND (tbl_itemhj.kodeitem = pkodeitem) ; --AND (tbl_itemhj.satuan = psatuan);
	END IF;



	RETURN iRet;
	
END;

 $$;


ALTER FUNCTION public.upd_hargapokok_v2(pkodeitem character varying, psatuan character varying, phargaupdate numeric, pdesdigit integer, psavehj boolean) OWNER TO sysi5adm;

--
-- Name: upd_hargapokok_v2(character varying, character varying, numeric, integer, boolean, timestamp without time zone); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION upd_hargapokok_v2(pkodeitem character varying, psatuan character varying, phargaupdate numeric, pdesdigit integer, psavehj boolean, ptanggal timestamp without time zone) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
  iRet INT;
  dDasar NUMERIC;
BEGIN

	-- modif yana 04/04/2025
	-- update dateupd di tbl_item, tbl_itemhj, tbl_itemsatuanjml
	
	iRet = 0;
	SELECT (phargaupdate / CASE WHEN tbl_itemsatuanjml.jumlahkonv=0 THEN 1 ELSE tbl_itemsatuanjml.jumlahkonv END) INTO dDasar
	FROM tbl_itemsatuanjml WHERE (kodeitem = pkodeitem) AND (satuan = psatuan);
    
	dDasar = ROUND(dDasar, pdesdigit);

	UPDATE tbl_itemsatuanjml SET hargapokok = dDasar * jumlahkonv, dateupd = ptanggal 
	WHERE kodeitem = pkodeitem ;

	UPDATE tbl_item SET hargapokok = dDasar, dateupd = ptanggal  WHERE (kodeitem = pkodeitem);

	-- add dwita (01/08/18) 
	-- hitung harga jual berdasarkan persentase 
	if(psavehj = true) THEN 
		
		UPDATE tbl_item SET hargajual1 = (hargapokok  + (hargapokok * prhargajual1 / 100 ))
		WHERE (kodeitem = pkodeitem) AND (satuan = psatuan);

		
		UPDATE tbl_itemhj set hargajual = tbl_query_stok.hargajual, dateupd = ptanggal  
		FROM(
			SELECT (tbl_itemsatuanjml.hargapokok + (tbl_itemsatuanjml.hargapokok  * tbl_itemhj.prosentase / 100)) As hargajual, 
			tbl_itemhj.satuan, tbl_itemhj.kodeitem, tbl_itemhj.level, tbl_itemhj.jmlsampai
			FROM tbl_itemsatuanjml 
			INNER JOIN tbl_itemhj ON (tbl_itemhj.kodeitem = tbl_itemsatuanjml.kodeitem)
			WHERE tbl_itemsatuanjml.kodeitem IN(tbl_itemhj.kodeitem) and tbl_itemsatuanjml.satuan IN(tbl_itemhj.satuan)
		) As tbl_query_stok 
			WHERE tbl_query_stok.kodeitem in(tbl_itemhj.kodeitem) 
			AND tbl_query_stok.satuan IN(tbl_itemhj.satuan) 
			AND tbl_query_stok.level IN(tbl_itemhj.level)
			AND tbl_query_stok.jmlsampai IN(tbl_itemhj.jmlsampai)
			AND (tbl_itemhj.kodeitem = pkodeitem) ; --AND (tbl_itemhj.satuan = psatuan);
	END IF;



	RETURN iRet;
	
END;

 $$;


ALTER FUNCTION public.upd_hargapokok_v2(pkodeitem character varying, psatuan character varying, phargaupdate numeric, pdesdigit integer, psavehj boolean, ptanggal timestamp without time zone) OWNER TO sysi5adm;

--
-- Name: update_hj_jumlah_2(character varying, character varying, character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, character varying, character varying, character varying, numeric, numeric, numeric, numeric, numeric, numeric, numeric, numeric, numeric, character varying, character varying, character varying, character varying, character varying, character varying, numeric, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_hj_jumlah_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, id1 character varying, id2 character varying, id3 character varying, id4 character varying, hj1 numeric, hj2 numeric, hj3 numeric, hj4 numeric, jml1 numeric, jml2 numeric, jml3 numeric, jml4 numeric, dkonv numeric, stipeitem character varying, sket character varying, sstatus character varying, smu character varying, sser character varying, skonsi character varying, dpoin numeric, dkomsales numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     

   DECLARE sid VARCHAR;
   DECLARE acc_hppj VARCHAR;
   DECLARE acc_pdpt VARCHAR;
   DECLARE acc_pers VARCHAR;
   DECLARE acc_pdptjs VARCHAR;
   DECLARE acc_nininv VARCHAR;
   DECLARE acc_itdlmproses VARCHAR;
   DECLARE acc_item_tk VARCHAR;
   DECLARE acc_item_ov VARCHAR;
   DECLARE scek VARCHAR;
   DECLARE dproc NUMERIC;	

BEGIN

	
	
	-- update 2013-07-27 --
	-- update ugi 2015-05-04 --
	-- update cok 2016-08-09 : tabah date update --
	-- update cok 2017-05-03 : tambahan field new insert hppsys, opsi flex = false
	-- update 21.7.17 : perbaikan jika ubah harga pada datasheet. data pada item_hj dihapus agar tidak error saat edit.

	SELECT kodeacc INTO acc_hppj
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_HPP' AND acckantor = sdept;

	SELECT kodeacc INTO acc_pdpt
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_JUAL' AND acckantor = sdept;

	SELECT kodeacc INTO acc_pers
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_PERS' AND acckantor = sdept;

	SELECT kodeacc INTO acc_pdptjs
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_JASA' AND acckantor = sdept;

	SELECT kodeacc INTO acc_nininv
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_NONINVENTORY' AND acckantor = sdept;
	
	SELECT kodeacc INTO acc_itdlmproses
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_DLM_PROSES' AND acckantor = sdept;
	
	SELECT kodeacc INTO acc_item_tk
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_TENAGA_KERJA' AND acckantor = sdept;
	
	SELECT kodeacc INTO acc_item_ov
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_OVERHEAD' AND acckantor = sdept;

	IF (sstatus = '**new') THEN

		IF (dkonv = 1) THEN

		   SELECT jenis INTO scek
		   FROM tbl_itemjenis WHERE jenis = sjenis;

		   IF (scek is null) THEN
			INSERT INTO tbl_itemjenis(jenis, ketjenis) VALUES (substring(sjenis from 1 for 10), substring(sjenis from 1 for 100));			
		   END IF;

		   SELECT merek INTO scek
		   FROM tbl_itemmerek WHERE merek = smerek;

		   IF (scek is null) THEN
			INSERT INTO tbl_itemmerek(merek, ketmerek) VALUES (substring(smerek from 1 for 20), substring(smerek from 1 for 100));
		   END IF;

		   SELECT satuan INTO scek
		   FROM tbl_itemsatuan WHERE satuan = ssatuan;

		   IF (scek is null) THEN
			INSERT INTO tbl_itemsatuan(satuan, ketsatuan) VALUES (substring(ssatuan from 1 for 20), substring(ssatuan from 1 for 100));
		   END IF;

		

		

		   INSERT INTO tbl_item(kodeitem, namaitem, jenis, tipe, matauang, serial, konsinyasi, stokmin, sistemhargajual,
		   rak, satuan,keterangan, acc_hpp, acc_pendapatan, acc_persediaan, acc_jasa,acc_noninventory,acc_perbahanbaku, acc_bytenagakerja, acc_byoverhead, 
		   dept,merek,statusjual, opsiflexhargajual, hppsys)
		   VALUES (skodeitem,snamaitem,sjenis,stipeitem,smu,sser,skonsi,0,'J',
		   srak, ssatuan, sket, acc_hppj, acc_pdpt, acc_pers, acc_pdptjs, acc_nininv, acc_itdlmproses, acc_item_tk, acc_item_ov, 
		   sdept,smerek,'Y', false, '1');

		   sid = sdept || '-' || skodeitem || '-' || now() || '-1' ;
		   IF (skodebar = '') THEN
			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)
			VALUES(sid, skodeitem,ssatuan,dkonv,NULL,dhargapokok,'D',now(),dpoin,dkomsales);
		   ELSE
			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)
			VALUES(sid, skodeitem,ssatuan,dkonv,skodebar,dhargapokok,'D',now(),dpoin,dkomsales);
		   END IF;



		ELSE


		   --update--

		   SELECT satuan INTO scek
		   FROM tbl_itemsatuan WHERE satuan = ssatuan;

		   IF (scek is null) THEN
			INSERT INTO tbl_itemsatuan(satuan, ketsatuan) VALUES (substring(ssatuan from 1 for 20), substring(ssatuan from 1 for 100));
		   END IF;

		   --update--

		   sid = sdept || '-' || skodeitem || '-' || now() || '-1' ;

		   IF (skodebar = '') THEN

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)
			VALUES(sid, skodeitem,ssatuan,dkonv,NULL,dhargapokok,'K',now(),dpoin,dkomsales);

		   ELSE

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)
			VALUES(sid, skodeitem,ssatuan,dkonv,skodebar,dhargapokok,'K',now(),dpoin,dkomsales);

		   END IF;
		 
		END IF;

	ELSE

		IF (smerek <> '') THEN 
			UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, merek = smerek, rak = srak, keterangan = sket, dateupd = now() WHERE (kodeitem = skodeitem);
		ELSE
			UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, rak = srak, keterangan = sket, dateupd = now() WHERE (kodeitem = skodeitem);
		END IF;

	END IF;


	-- update 21.7.17
	-- dikosongkan dulu agar dibuat baru saja.	
	DELETE FROM tbl_itemhj WHERE (kodeitem = skodeitem) AND (tipehj = 'J') AND (satuan = ssatuan);
	id1 = '';
	id2 = '';
	id3 = '';
	id4 = '';
	

	IF (id1 <> '') THEN
	
		IF (dhargapokok > 0) THEN

			dproc = ((hj1 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;

		UPDATE tbl_itemhj SET hargajual = hj1, jmlsampai = jml1, prosentase = dproc WHERE (iddetail = id1);

	ELSEIF (id1 = '' AND jml1 <> 0) THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj1 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		sid = sdept || '-' || skodeitem || '-J1-' || jml1 || '-' || ssatuan;

		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, jmlsampai, satuan, hargajual, dateupd, prosentase)

		VALUES (sid, skodeitem, 'J', jml1, ssatuan, hj1, now(), dproc);

	END IF;



	IF (id2 <> '') THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj2 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		UPDATE tbl_itemhj SET hargajual = hj2, jmlsampai = jml2, prosentase = dproc WHERE (iddetail = id2);

	ELSEIF (id2 = '' AND jml2 <> 0) THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj2 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		sid = sdept || '-' || skodeitem || '-J2-' || jml2 || '-' || ssatuan;
		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, jmlsampai, satuan, hargajual, dateupd, prosentase)
		VALUES (sid, skodeitem, 'J', jml2, ssatuan, hj2, now(), dproc);

	END IF;

	

	IF (id3 <> '') THEN
		IF (dhargapokok > 0) THEN
			dproc = ((hj3 - dhargapokok) / dhargapokok) * 100;
		ELSE

			dproc = 100;

		END IF;	

		UPDATE tbl_itemhj SET hargajual = hj3, jmlsampai = jml3, prosentase = dproc WHERE (iddetail = id3);

	ELSEIF (id3 = '' AND jml3 <> 0) THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj3 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		sid = sdept || '-' || skodeitem || '-J3-' || jml3 || '-' || ssatuan;

		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, jmlsampai, satuan, hargajual, dateupd, prosentase)

		VALUES (sid, skodeitem, 'J', jml3, ssatuan, hj3, now(), dproc);

	END IF;



	IF (id4 <> '') THEN

		IF (dhargapokok > 0) THEN
			dproc = ((hj4 - dhargapokok) / dhargapokok) * 100;
		ELSE
			dproc = 100;
		END IF;	

		UPDATE tbl_itemhj SET hargajual = hj4, jmlsampai = jml4, prosentase = dproc WHERE (iddetail = id4);

	ELSEIF (id4 = '' AND jml4 <> 0) THEN

		IF (dhargapokok > 0) THEN
			dproc = ((hj4 - dhargapokok) / dhargapokok) * 100;
		ELSE
			dproc = 100;
		END IF;	

		sid = sdept || '-' || skodeitem || '-J4-' || jml4 || '-' || ssatuan;

		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, jmlsampai, satuan, hargajual, dateupd, prosentase)
		VALUES (sid, skodeitem, 'J', jml4, ssatuan, hj4, now(), dproc);

	END IF;



	UPDATE tbl_item SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET poin = dpoin WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET komisisales = dkomsales WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	IF (skodebar != '') THEN
		UPDATE tbl_itemsatuanjml SET kodebarcode = skodebar WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	ELSE
		UPDATE tbl_itemsatuanjml SET kodebarcode = NULL WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	END IF;

RETURN 0;



END;

$$;


ALTER FUNCTION public.update_hj_jumlah_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, id1 character varying, id2 character varying, id3 character varying, id4 character varying, hj1 numeric, hj2 numeric, hj3 numeric, hj4 numeric, jml1 numeric, jml2 numeric, jml3 numeric, jml4 numeric, dkonv numeric, stipeitem character varying, sket character varying, sstatus character varying, smu character varying, sser character varying, skonsi character varying, dpoin numeric, dkomsales numeric) OWNER TO sysi5adm;

--
-- Name: update_hj_level_2(character varying, character varying, character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, character varying, character varying, character varying, numeric, numeric, numeric, numeric, numeric, character varying, character varying, character varying, character varying, character varying, character varying, numeric, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_hj_level_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, id1 character varying, id2 character varying, id3 character varying, id4 character varying, hj1 numeric, hj2 numeric, hj3 numeric, hj4 numeric, dkonv numeric, stipeitem character varying, sket character varying, sstatus character varying, smu character varying, sser character varying, skonsi character varying, dpoin numeric, dkomsales numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     

   DECLARE sid VARCHAR;

   DECLARE acc_hppj VARCHAR;

   DECLARE acc_pdpt VARCHAR;

   DECLARE acc_pers VARCHAR;

   DECLARE acc_pdptjs VARCHAR;

   DECLARE acc_nininv VARCHAR;

   DECLARE acc_itdlmproses VARCHAR;
   
   DECLARE acc_item_tk VARCHAR;
   
   DECLARE acc_item_ov VARCHAR;

   DECLARE scek VARCHAR;



   DECLARE dproc NUMERIC;	



BEGIN

	

	-- update 2013-07-27 --
	-- update ugi 2015-05-04 --
	-- update cok 2016-08-09 : tabah date update --
	-- update cok 2017-05-03 : tambahan field new insert hppsys, opsi flex = false


	SELECT kodeacc INTO acc_hppj

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_HPP' AND acckantor = sdept;

	

	SELECT kodeacc INTO acc_pdpt

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_JUAL' AND acckantor = sdept;



	SELECT kodeacc INTO acc_pers

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_PERS' AND acckantor = sdept;



	SELECT kodeacc INTO acc_pdptjs

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_JASA' AND acckantor = sdept;



	SELECT kodeacc INTO acc_nininv

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_NONINVENTORY' AND acckantor = sdept;


	SELECT kodeacc INTO acc_itdlmproses
	
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_DLM_PROSES' AND acckantor = sdept;
	
	SELECT kodeacc INTO acc_item_tk
	
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_TENAGA_KERJA' AND acckantor = sdept;
	
	SELECT kodeacc INTO acc_item_ov
	
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_OVERHEAD' AND acckantor = sdept;



	IF (sstatus = '**new') THEN



		IF (dkonv = 1) THEN



		   SELECT jenis INTO scek

		   FROM tbl_itemjenis WHERE jenis = sjenis;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemjenis(jenis, ketjenis) VALUES (substring(sjenis from 1 for 10), substring(sjenis from 1 for 100));

			

		   END IF;



		   SELECT merek INTO scek

		   FROM tbl_itemmerek WHERE merek = smerek;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemmerek(merek, ketmerek) VALUES (substring(smerek from 1 for 20), substring(smerek from 1 for 100));

			

		   END IF;



		   SELECT satuan INTO scek

		   FROM tbl_itemsatuan WHERE satuan = ssatuan;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemsatuan(satuan, ketsatuan) VALUES (substring(ssatuan from 1 for 20), substring(ssatuan from 1 for 100));

			

		   END IF;

		

		

		   INSERT INTO tbl_item(kodeitem, namaitem, jenis, tipe, matauang, serial, konsinyasi, stokmin, sistemhargajual,
		   rak, satuan,keterangan, acc_hpp, acc_pendapatan, acc_persediaan, acc_jasa,acc_noninventory, acc_perbahanbaku, acc_bytenagakerja, acc_byoverhead, 
		   dept,merek,statusjual, opsiflexhargajual, hppsys)
		   VALUES (skodeitem,snamaitem,sjenis,stipeitem,smu,sser,skonsi,0,'L',
		   srak, ssatuan, sket, acc_hppj, acc_pdpt, acc_pers, acc_pdptjs, acc_nininv, acc_itdlmproses, acc_item_tk, acc_item_ov, 
		   sdept,smerek,'Y', false, '1');



		   sid = sdept || '-' || skodeitem || '-' || now() || '-1' ;

		   IF (skodebar = '') THEN

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)

			VALUES(sid, skodeitem,ssatuan,dkonv,NULL,dhargapokok,'D',now(),dpoin,dkomsales);

		   ELSE

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)

			VALUES(sid, skodeitem,ssatuan,dkonv,skodebar,dhargapokok,'D',now(),dpoin,dkomsales);

		   END IF;



		ELSE



		   --update--

		   SELECT satuan INTO scek

		   FROM tbl_itemsatuan WHERE satuan = ssatuan;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemsatuan(satuan, ketsatuan) VALUES (substring(ssatuan from 1 for 20), substring(ssatuan from 1 for 100));

			

		   END IF;

		   --update--



		   sid = sdept || '-' || skodeitem || '-' || now() || '-1' ;

		   IF (skodebar = '') THEN

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)

			VALUES(sid, skodeitem,ssatuan,dkonv,NULL,dhargapokok,'K',now(),dpoin,dkomsales);

		   ELSE

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)

			VALUES(sid, skodeitem,ssatuan,dkonv,skodebar,dhargapokok,'K',now(),dpoin,dkomsales);

		   END IF;

		   

		END IF;

		



	ELSE



		IF (smerek <> '') THEN 

			UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, merek = smerek, rak = srak, keterangan = sket, dateupd = now() WHERE (kodeitem = skodeitem);

		ELSE

			UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, rak = srak, keterangan = sket, dateupd = now() WHERE (kodeitem = skodeitem);

		END IF;



	END IF;



	IF (id1 <> '') THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj1 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;

		

		UPDATE tbl_itemhj SET hargajual = hj1, prosentase = dproc WHERE (iddetail = id1);

	ELSEIF (id1 = '' AND hj1 <> 0) THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj1 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;

		sid = sdept || '-' || skodeitem || '-L-1-' || ssatuan;

		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, "level", satuan, hargajual, dateupd, prosentase)

		VALUES (sid, skodeitem, 'L', 1, ssatuan, hj1, now(), dproc);

	END IF;



	IF (id2 <> '') THEN

	

		IF (dhargapokok > 0) THEN

			dproc = ((hj2 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;

		

		UPDATE tbl_itemhj SET hargajual = hj2, prosentase = dproc WHERE (iddetail = id2);

	ELSEIF (id2 = '' AND hj2 <> 0) THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj2 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		sid = sdept || '-' || skodeitem || '-L-2-' || ssatuan;

		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, "level", satuan, hargajual, dateupd, prosentase)

		VALUES (sid, skodeitem, 'L', 2, ssatuan, hj2, now(), dproc);

	END IF;

	

	IF (id3 <> '') THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj3 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		UPDATE tbl_itemhj SET hargajual = hj3, prosentase = dproc WHERE (iddetail = id3);

	ELSEIF (id3 = '' AND hj3 <> 0) THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj3 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		sid = sdept || '-' || skodeitem || '-L-3-' || ssatuan;

		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, "level", satuan, hargajual, dateupd, prosentase)

		VALUES (sid, skodeitem, 'L', 3, ssatuan, hj3, now(), dproc);

	END IF;



	IF (id4 <> '') THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj4 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		UPDATE tbl_itemhj SET hargajual = hj4, prosentase = dproc WHERE (iddetail = id4);

	ELSEIF (id4 = '' AND hj4 <> 0) THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj4 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		sid = sdept || '-' || skodeitem || '-L-4-' || ssatuan;

		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, "level", satuan, hargajual, dateupd, prosentase)

		VALUES (sid, skodeitem, 'L', 4, ssatuan, hj4, now(), dproc);

	END IF;



	



	UPDATE tbl_item SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET poin = dpoin WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET komisisales = dkomsales WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	IF (skodebar != '') THEN
		UPDATE tbl_itemsatuanjml SET kodebarcode = skodebar WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	ELSE
		UPDATE tbl_itemsatuanjml SET kodebarcode = NULL WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	END IF;

	

RETURN 0;



END;

$$;


ALTER FUNCTION public.update_hj_level_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, id1 character varying, id2 character varying, id3 character varying, id4 character varying, hj1 numeric, hj2 numeric, hj3 numeric, hj4 numeric, dkonv numeric, stipeitem character varying, sket character varying, sstatus character varying, smu character varying, sser character varying, skonsi character varying, dpoin numeric, dkomsales numeric) OWNER TO sysi5adm;

--
-- Name: update_hj_level_2(character varying, character varying, character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, character varying, character varying, character varying, character varying, character varying, numeric, numeric, numeric, numeric, numeric, numeric, numeric, character varying, character varying, character varying, character varying, character varying, character varying, numeric, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_hj_level_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, id1 character varying, id2 character varying, id3 character varying, id4 character varying, id5 character varying, id6 character varying, hj1 numeric, hj2 numeric, hj3 numeric, hj4 numeric, hj5 numeric, hj6 numeric, dkonv numeric, stipeitem character varying, sket character varying, sstatus character varying, smu character varying, sser character varying, skonsi character varying, dpoin numeric, dkomsales numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     

   DECLARE sid VARCHAR;

   DECLARE acc_hppj VARCHAR;

   DECLARE acc_pdpt VARCHAR;

   DECLARE acc_pers VARCHAR;

   DECLARE acc_pdptjs VARCHAR;

   DECLARE acc_nininv VARCHAR;

   DECLARE acc_itdlmproses VARCHAR;
   
   DECLARE acc_item_tk VARCHAR;
   
   DECLARE acc_item_ov VARCHAR;

   DECLARE scek VARCHAR;



   DECLARE dproc NUMERIC;	



BEGIN

	

	-- update 2013-07-27 --
	-- update ugi 2015-05-04 --
	-- update cok 2016-08-09 : tabah date update --
	-- update cok 2017-05-03 : tambahan field new insert hppsys, opsi flex = false


	SELECT kodeacc INTO acc_hppj

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_HPP' AND acckantor = sdept;

	

	SELECT kodeacc INTO acc_pdpt

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_JUAL' AND acckantor = sdept;



	SELECT kodeacc INTO acc_pers

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_PERS' AND acckantor = sdept;



	SELECT kodeacc INTO acc_pdptjs

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_JASA' AND acckantor = sdept;



	SELECT kodeacc INTO acc_nininv

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_NONINVENTORY' AND acckantor = sdept;


	SELECT kodeacc INTO acc_itdlmproses
	
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_DLM_PROSES' AND acckantor = sdept;
	
	SELECT kodeacc INTO acc_item_tk
	
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_TENAGA_KERJA' AND acckantor = sdept;
	
	SELECT kodeacc INTO acc_item_ov
	
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_OVERHEAD' AND acckantor = sdept;



	IF (sstatus = '**new') THEN



		IF (dkonv = 1) THEN



		   SELECT jenis INTO scek

		   FROM tbl_itemjenis WHERE jenis = sjenis;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemjenis(jenis, ketjenis) VALUES (substring(sjenis from 1 for 10), substring(sjenis from 1 for 100));

			

		   END IF;



		   SELECT merek INTO scek

		   FROM tbl_itemmerek WHERE merek = smerek;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemmerek(merek, ketmerek) VALUES (substring(smerek from 1 for 20), substring(smerek from 1 for 100));

			

		   END IF;



		   SELECT satuan INTO scek

		   FROM tbl_itemsatuan WHERE satuan = ssatuan;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemsatuan(satuan, ketsatuan) VALUES (substring(ssatuan from 1 for 20), substring(ssatuan from 1 for 100));

			

		   END IF;

		

		

		   INSERT INTO tbl_item(kodeitem, namaitem, jenis, tipe, matauang, serial, konsinyasi, stokmin, sistemhargajual,
		   rak, satuan,keterangan, acc_hpp, acc_pendapatan, acc_persediaan, acc_jasa,acc_noninventory, acc_perbahanbaku, acc_bytenagakerja, acc_byoverhead, 
		   dept,merek,statusjual, opsiflexhargajual, hppsys)
		   VALUES (skodeitem,snamaitem,sjenis,stipeitem,smu,sser,skonsi,0,'L',
		   srak, ssatuan, sket, acc_hppj, acc_pdpt, acc_pers, acc_pdptjs, acc_nininv, acc_itdlmproses, acc_item_tk, acc_item_ov, 
		   sdept,smerek,'Y', false, '1');



		   sid = sdept || '-' || skodeitem || '-' || now() || '-1' ;

		   IF (skodebar = '') THEN

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)

			VALUES(sid, skodeitem,ssatuan,dkonv,NULL,dhargapokok,'D',now(),dpoin,dkomsales);

		   ELSE

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)

			VALUES(sid, skodeitem,ssatuan,dkonv,skodebar,dhargapokok,'D',now(),dpoin,dkomsales);

		   END IF;



		ELSE



		   --update--

		   SELECT satuan INTO scek

		   FROM tbl_itemsatuan WHERE satuan = ssatuan;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemsatuan(satuan, ketsatuan) VALUES (substring(ssatuan from 1 for 20), substring(ssatuan from 1 for 100));

			

		   END IF;

		   --update--



		   sid = sdept || '-' || skodeitem || '-' || now() || '-1' ;

		   IF (skodebar = '') THEN

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)

			VALUES(sid, skodeitem,ssatuan,dkonv,NULL,dhargapokok,'K',now(),dpoin,dkomsales);

		   ELSE

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)

			VALUES(sid, skodeitem,ssatuan,dkonv,skodebar,dhargapokok,'K',now(),dpoin,dkomsales);

		   END IF;

		   

		END IF;

		



	ELSE



		IF (smerek <> '') THEN 

			UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, merek = smerek, rak = srak, keterangan = sket, dateupd = now() WHERE (kodeitem = skodeitem);

		ELSE

			UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, rak = srak, keterangan = sket, dateupd = now() WHERE (kodeitem = skodeitem);

		END IF;



	END IF;



	IF (id1 <> '') THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj1 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;

		

		UPDATE tbl_itemhj SET hargajual = hj1, prosentase = dproc WHERE (iddetail = id1);

	ELSEIF (id1 = '' AND hj1 <> 0) THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj1 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;

		sid = sdept || '-' || skodeitem || '-L-1-' || ssatuan;

		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, "level", satuan, hargajual, dateupd, prosentase)

		VALUES (sid, skodeitem, 'L', 1, ssatuan, hj1, now(), dproc);

	END IF;



	IF (id2 <> '') THEN

	

		IF (dhargapokok > 0) THEN

			dproc = ((hj2 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;

		

		UPDATE tbl_itemhj SET hargajual = hj2, prosentase = dproc WHERE (iddetail = id2);

	ELSEIF (id2 = '' AND hj2 <> 0) THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj2 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		sid = sdept || '-' || skodeitem || '-L-2-' || ssatuan;

		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, "level", satuan, hargajual, dateupd, prosentase)

		VALUES (sid, skodeitem, 'L', 2, ssatuan, hj2, now(), dproc);

	END IF;

	

	IF (id3 <> '') THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj3 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		UPDATE tbl_itemhj SET hargajual = hj3, prosentase = dproc WHERE (iddetail = id3);

	ELSEIF (id3 = '' AND hj3 <> 0) THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj3 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		sid = sdept || '-' || skodeitem || '-L-3-' || ssatuan;

		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, "level", satuan, hargajual, dateupd, prosentase)

		VALUES (sid, skodeitem, 'L', 3, ssatuan, hj3, now(), dproc);

	END IF;



	IF (id4 <> '') THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj4 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		UPDATE tbl_itemhj SET hargajual = hj4, prosentase = dproc WHERE (iddetail = id4);

	ELSEIF (id4 = '' AND hj4 <> 0) THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj4 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		sid = sdept || '-' || skodeitem || '-L-4-' || ssatuan;

		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, "level", satuan, hargajual, dateupd, prosentase)

		VALUES (sid, skodeitem, 'L', 4, ssatuan, hj4, now(), dproc);

	END IF;


	IF (id5 <> '') THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj5 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		UPDATE tbl_itemhj SET hargajual = hj5, prosentase = dproc WHERE (iddetail = id5);

	ELSEIF (id5 = '' AND hj5 <> 0) THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj5 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		sid = sdept || '-' || skodeitem || '-L-5-' || ssatuan;

		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, "level", satuan, hargajual, dateupd, prosentase)

		VALUES (sid, skodeitem, 'L', 5, ssatuan, hj5, now(), dproc);

	END IF;

	IF (id6 <> '') THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj6 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		UPDATE tbl_itemhj SET hargajual = hj6, prosentase = dproc WHERE (iddetail = id6);

	ELSEIF (id6 = '' AND hj6 <> 0) THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj6 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		sid = sdept || '-' || skodeitem || '-L-6-' || ssatuan;

		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, "level", satuan, hargajual, dateupd, prosentase)

		VALUES (sid, skodeitem, 'L', 6, ssatuan, hj6, now(), dproc);

	END IF;






	



	UPDATE tbl_item SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET poin = dpoin WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET komisisales = dkomsales WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	IF (skodebar != '') THEN
		UPDATE tbl_itemsatuanjml SET kodebarcode = skodebar WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	ELSE
		UPDATE tbl_itemsatuanjml SET kodebarcode = NULL WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	END IF;

	

RETURN 0;



END;

$$;


ALTER FUNCTION public.update_hj_level_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, id1 character varying, id2 character varying, id3 character varying, id4 character varying, id5 character varying, id6 character varying, hj1 numeric, hj2 numeric, hj3 numeric, hj4 numeric, hj5 numeric, hj6 numeric, dkonv numeric, stipeitem character varying, sket character varying, sstatus character varying, smu character varying, sser character varying, skonsi character varying, dpoin numeric, dkomsales numeric) OWNER TO sysi5adm;

--
-- Name: update_hj_one_2(character varying, character varying, character varying, character varying, character varying, character varying, character varying, character varying, numeric, numeric, numeric, character varying, character varying, character varying, character varying, character varying, character varying, numeric, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_hj_one_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, hj1 numeric, dkonv numeric, stipeitem character varying, sket character varying, sstatus character varying, smu character varying, sser character varying, skonsi character varying, dpoin numeric, dkomsales numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     

   DECLARE sid VARCHAR;

   DECLARE acc_hppj VARCHAR;

   DECLARE acc_pdpt VARCHAR;

   DECLARE acc_pers VARCHAR;

   DECLARE acc_pdptjs VARCHAR;

   DECLARE acc_nininv VARCHAR;

   DECLARE acc_itdlmproses VARCHAR;
   
   DECLARE acc_item_tk VARCHAR;
   
   DECLARE acc_item_ov VARCHAR;
   

   DECLARE scek VARCHAR;

   DECLARE dproc NUMERIC;



BEGIN



	-- update 2013-07-27 --
	-- update ugi 2015-05-04 --
	-- update cok 2016-08-09 : tabah date update --
	-- update cok 2017-05-03 : tambahan field new insert hppsys, opsi flex = false


	SELECT kodeacc INTO acc_hppj

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_HPP' AND acckantor = sdept;

	

	SELECT kodeacc INTO acc_pdpt

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_JUAL' AND acckantor = sdept;



	SELECT kodeacc INTO acc_pers

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_PERS' AND acckantor = sdept;



	SELECT kodeacc INTO acc_pdptjs

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_JASA' AND acckantor = sdept;



	SELECT kodeacc INTO acc_nininv

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_NONINVENTORY' AND acckantor = sdept;


	SELECT kodeacc INTO acc_itdlmproses
	
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_DLM_PROSES' AND acckantor = sdept;
	
	
	SELECT kodeacc INTO acc_item_tk
	
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_TENAGA_KERJA' AND acckantor = sdept;
	
	
	SELECT kodeacc INTO acc_item_ov
	
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_OVERHEAD' AND acckantor = sdept;


	IF (sstatus = '**new') THEN



		IF (dkonv = 1) THEN



		   SELECT jenis INTO scek

		   FROM tbl_itemjenis WHERE jenis = sjenis;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemjenis(jenis, ketjenis) VALUES (substring(sjenis from 1 for 10), substring(sjenis from 1 for 100));

		   END IF;



		   SELECT merek INTO scek

		   FROM tbl_itemmerek WHERE merek = smerek;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemmerek(merek, ketmerek) VALUES (substring(smerek from 1 for 20), substring(smerek from 1 for 100));

		   END IF;



		   SELECT satuan INTO scek

		   FROM tbl_itemsatuan WHERE satuan = ssatuan;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemsatuan(satuan, ketsatuan) VALUES (substring(ssatuan from 1 for 20), substring(ssatuan from 1 for 100));

		   END IF;

		

		   IF (dhargapokok > 0) THEN

			dproc = ((hj1 - dhargapokok) / dhargapokok) * 100;

		   ELSE

			dproc = 100;

		   END IF;

		

		   INSERT INTO tbl_item(kodeitem, namaitem, jenis, tipe, matauang, serial, konsinyasi, stokmin, sistemhargajual,hargajual1,prhargajual1,
		   rak, satuan,keterangan, acc_hpp, acc_pendapatan, acc_persediaan, acc_jasa,acc_noninventory, acc_perbahanbaku, acc_bytenagakerja, acc_byoverhead, 
		   dept,merek,statusjual, opsiflexhargajual, hppsys)
		   VALUES (skodeitem,snamaitem,sjenis,stipeitem,smu,sser,skonsi,0,'O',hj1,dproc,
		   srak, ssatuan, sket, acc_hppj, acc_pdpt, acc_pers, acc_pdptjs, acc_nininv, acc_itdlmproses, acc_item_tk, acc_item_ov, 
		   sdept,smerek,'Y', false, '1');



		   sid = sdept || '-' || skodeitem || '-' || now() || '-1' ;

		   IF (skodebar = '') THEN

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)

			VALUES(sid, skodeitem,ssatuan,dkonv,NULL,dhargapokok,'D',now(),dpoin,dkomsales);

		   ELSE

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)

			VALUES(sid, skodeitem,ssatuan,dkonv,skodebar,dhargapokok,'D',now(),dpoin,dkomsales);

		   END IF;

		   

		END IF;

		



	ELSE

		IF (dhargapokok > 0) THEN

			dproc = ((hj1 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		   END IF;



		IF (smerek <> '') THEN 

			UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, merek = smerek, rak = srak, keterangan = sket,

			hargajual1 = hj1, prhargajual1 = dproc, dateupd = now()

			WHERE (kodeitem = skodeitem);

		ELSE

			UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, rak = srak, keterangan = sket,

			hargajual1 = hj1, prhargajual1 = dproc, dateupd = now()

			WHERE (kodeitem = skodeitem);

		END IF;





	END IF;



	

	UPDATE tbl_item SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET poin = dpoin WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET komisisales = dkomsales WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	IF (skodebar != '') THEN
		UPDATE tbl_itemsatuanjml SET kodebarcode = skodebar WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	ELSE
		UPDATE tbl_itemsatuanjml SET kodebarcode = NULL WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	END IF;
	

RETURN 0;



END;

$$;


ALTER FUNCTION public.update_hj_one_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, hj1 numeric, dkonv numeric, stipeitem character varying, sket character varying, sstatus character varying, smu character varying, sser character varying, skonsi character varying, dpoin numeric, dkomsales numeric) OWNER TO sysi5adm;

--
-- Name: update_hj_satuan_2(character varying, character varying, character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, numeric, numeric, character varying, character varying, character varying, character varying, character varying, character varying, numeric, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_hj_satuan_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, id1 character varying, hj1 numeric, dkonv numeric, stipeitem character varying, sket character varying, sstatus character varying, smu character varying, sser character varying, skonsi character varying, dpoin numeric, dkomsales numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     

   DECLARE sid VARCHAR;

   DECLARE acc_hppj VARCHAR;

   DECLARE acc_pdpt VARCHAR;

   DECLARE acc_pers VARCHAR;

   DECLARE acc_pdptjs VARCHAR;

   DECLARE acc_nininv VARCHAR;

   DECLARE acc_itdlmproses VARCHAR;
   
   DECLARE acc_item_tk VARCHAR;
   
   DECLARE acc_item_ov VARCHAR;


   DECLARE scek VARCHAR;



   DECLARE dproc NUMERIC;	

   

BEGIN



	-- update 2013-07-27 --

	-- update ugi 2015-05-04 --
	-- update cok 2016-08-09 : tabah date update --
	-- update cok 2017-05-03 : tambahan field new insert hppsys, opsi flex = false


	SELECT kodeacc INTO acc_hppj

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_HPP' AND acckantor = sdept;

	

	SELECT kodeacc INTO acc_pdpt

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_JUAL' AND acckantor = sdept;



	SELECT kodeacc INTO acc_pers

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_PERS' AND acckantor = sdept;



	SELECT kodeacc INTO acc_pdptjs

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_JASA' AND acckantor = sdept;



	SELECT kodeacc INTO acc_nininv

	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_NONINVENTORY' AND acckantor = sdept;


	
	SELECT kodeacc INTO acc_itdlmproses
	
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_DLM_PROSES' AND acckantor = sdept;
	
	
	SELECT kodeacc INTO acc_item_tk
	
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_TENAGA_KERJA' AND acckantor = sdept;
	
	
	SELECT kodeacc INTO acc_item_ov
	
	FROM tbl_perksetting WHERE accsetting = 'ACC_ITEM_OVERHEAD' AND acckantor = sdept;



	IF (sstatus = '**new') THEN



		IF (dkonv = 1) THEN



		   SELECT jenis INTO scek

		   FROM tbl_itemjenis WHERE jenis = sjenis;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemjenis(jenis, ketjenis) VALUES (substring(sjenis from 1 for 10), substring(sjenis from 1 for 100));

		   END IF;



		   SELECT merek INTO scek

		   FROM tbl_itemmerek WHERE merek = smerek;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemmerek(merek, ketmerek) VALUES (substring(smerek from 1 for 20), substring(smerek from 1 for 100));

		   END IF;



		   SELECT satuan INTO scek

		   FROM tbl_itemsatuan WHERE satuan = ssatuan;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemsatuan(satuan, ketsatuan) VALUES (substring(ssatuan from 1 for 20), substring(ssatuan from 1 for 100));

		   END IF;

		

		

		   INSERT INTO tbl_item(kodeitem, namaitem, jenis, tipe, matauang, serial, konsinyasi, stokmin, sistemhargajual,
		   rak, satuan,keterangan, acc_hpp, acc_pendapatan, acc_persediaan, acc_jasa,acc_noninventory, acc_perbahanbaku, acc_bytenagakerja, acc_byoverhead, 
		   dept,merek,statusjual, opsiflexhargajual, hppsys)
		   VALUES (skodeitem,snamaitem,sjenis,stipeitem,smu,sser,skonsi,0,'S',
		   srak, ssatuan, sket, acc_hppj, acc_pdpt, acc_pers, acc_pdptjs, acc_nininv, acc_itdlmproses, acc_item_tk, acc_item_ov, 
		   sdept,smerek,'Y', false, '1');



		   sid = sdept || '-' || skodeitem || '-' || now() || '-1' ;

		   IF (skodebar = '') THEN

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)

			VALUES(sid, skodeitem,ssatuan,dkonv,NULL,dhargapokok,'D',now(),dpoin,dkomsales);


		   ELSE

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)

			VALUES(sid, skodeitem,ssatuan,dkonv,skodebar,dhargapokok,'D',now(),dpoin,dkomsales);


		   END IF;



		ELSE


		   --update--

		   SELECT satuan INTO scek

		   FROM tbl_itemsatuan WHERE satuan = ssatuan;



		   IF (scek is null) THEN

			INSERT INTO tbl_itemsatuan(satuan, ketsatuan) VALUES (substring(ssatuan from 1 for 20), substring(ssatuan from 1 for 100));

			

		   END IF;

		   --update--

		   

		   sid = sdept || '-' || skodeitem || '-' || now() || '-1' ;

		   IF (skodebar = '') THEN

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)

			VALUES(sid, skodeitem,ssatuan,dkonv,NULL,dhargapokok,'K',now(),dpoin,dkomsales);

		   ELSE

			INSERT INTO tbl_itemsatuanjml(iddetail,kodeitem,satuan,jumlahkonv,kodebarcode,hargapokok,tipe,dateupd,poin,komisisales)

			VALUES(sid, skodeitem,ssatuan,dkonv,skodebar,dhargapokok,'K',now(),dpoin,dkomsales);

			

		   END IF;

		   

		END IF;

		



	ELSE



		IF (smerek <> '') THEN 

			UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, merek = smerek, rak = srak, keterangan = sket, dateupd = now() WHERE (kodeitem = skodeitem);

		ELSE

			UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, rak = srak, keterangan = sket, dateupd = now() WHERE (kodeitem = skodeitem);

		END IF;



	END IF;





	IF (id1 <> '') THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj1 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		UPDATE tbl_itemhj SET hargajual = hj1, prosentase = dproc WHERE (iddetail = id1);

	ELSEIF (id1 = '' AND hj1 <> 0) THEN

		IF (dhargapokok > 0) THEN

			dproc = ((hj1 - dhargapokok) / dhargapokok) * 100;

		ELSE

			dproc = 100;

		END IF;	

		sid = sdept || '-' || skodeitem || '-S-' || ssatuan;

		INSERT INTO tbl_itemhj(iddetail, kodeitem, tipehj, satuan, hargajual, dateupd, prosentase)

		VALUES (sid, skodeitem, 'S', ssatuan, hj1, now(), dproc);

	END IF;	

	UPDATE tbl_item SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET poin = dpoin WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	UPDATE tbl_itemsatuanjml SET komisisales = dkomsales WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);

	IF (skodebar != '') THEN
		UPDATE tbl_itemsatuanjml SET kodebarcode = skodebar WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	ELSE
		UPDATE tbl_itemsatuanjml SET kodebarcode = NULL WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	END IF;

	

RETURN 0;



END;

$$;


ALTER FUNCTION public.update_hj_satuan_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, id1 character varying, hj1 numeric, dkonv numeric, stipeitem character varying, sket character varying, sstatus character varying, smu character varying, sser character varying, skonsi character varying, dpoin numeric, dkomsales numeric) OWNER TO sysi5adm;

--
-- Name: update_hj_tip_2(character varying, character varying, character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_hj_tip_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, snewhj character varying, sket character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
   DECLARE sid VARCHAR;

BEGIN	

	-- update cok 2016-08-09 : tabah date update --

	IF (smerek <> '') THEN 
		UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, merek = smerek, rak = srak, keterangan = sket,
		sistemhargajual = snewhj, dateupd = now()
		WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, rak = srak, keterangan = sket,
		sistemhargajual = snewhj, dateupd = now()
		WHERE (kodeitem = skodeitem);
	END IF;

	UPDATE tbl_item SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	UPDATE tbl_itemsatuanjml SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	
RETURN 0;

END;
$$;


ALTER FUNCTION public.update_hj_tip_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, snewhj character varying, sket character varying) OWNER TO sysi5adm;

--
-- Name: update_hj_tip_2(character varying, character varying, character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, character varying, numeric, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_hj_tip_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, snewhj character varying, sket character varying, dstokmin numeric, shppsys character varying, ssupplier character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
   DECLARE sid VARCHAR;

BEGIN	

	-- update cok 2016-08-09 : tabah date update --

	IF (smerek <> '') THEN 
		UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, merek = smerek, rak = srak, keterangan = sket,
		sistemhargajual = snewhj, dateupd = now(), stokmin = dstokmin, hppsys = shppsys 
		WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, rak = srak, keterangan = sket,
		sistemhargajual = snewhj, dateupd = now(), stokmin = dstokmin, hppsys = shppsys 
		WHERE (kodeitem = skodeitem);
	END IF;

	IF (ssupplier <> '') THEN 
		UPDATE tbl_item SET supplier1 = ssupplier WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET supplier1 = null WHERE (kodeitem = skodeitem);
	END IF;
	
	UPDATE tbl_item SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	UPDATE tbl_itemsatuanjml SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	
RETURN 0;

END;
$$;


ALTER FUNCTION public.update_hj_tip_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, snewhj character varying, sket character varying, dstokmin numeric, shppsys character varying, ssupplier character varying) OWNER TO sysi5adm;

--
-- Name: update_hj_tip_2(character varying, character varying, character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, character varying, numeric, character varying, character varying, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_hj_tip_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, snewhj character varying, sket character varying, dstokmin numeric, shppsys character varying, ssupplier character varying, dpajak numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
   DECLARE sid VARCHAR;

BEGIN	

	-- update cok 2016-08-09 : tabah date update --

	IF (smerek <> '') THEN 
		UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, merek = smerek, rak = srak, keterangan = sket, sistempajak = dpajak,
		sistemhargajual = snewhj, dateupd = now(), stokmin = dstokmin, hppsys = shppsys 
		WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, rak = srak, keterangan = sket, sistempajak = dpajak,
		sistemhargajual = snewhj, dateupd = now(), stokmin = dstokmin, hppsys = shppsys 
		WHERE (kodeitem = skodeitem);
	END IF;

	IF (ssupplier <> '') THEN 
		UPDATE tbl_item SET supplier1 = ssupplier WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET supplier1 = null WHERE (kodeitem = skodeitem);
	END IF;
	
	UPDATE tbl_item SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	UPDATE tbl_itemsatuanjml SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	
RETURN 0;

END;
$$;


ALTER FUNCTION public.update_hj_tip_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, snewhj character varying, sket character varying, dstokmin numeric, shppsys character varying, ssupplier character varying, dpajak numeric) OWNER TO sysi5adm;

--
-- Name: update_hj_tip_2(character varying, character varying, character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, character varying, numeric, character varying, character varying, numeric, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_hj_tip_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, snewhj character varying, sket character varying, dstokmin numeric, shppsys character varying, ssupplier character varying, dpajak numeric, sjenispajak character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
   DECLARE sid VARCHAR;

BEGIN	

	-- update cok 2016-08-09 : tabah date update --

	IF (smerek <> '') THEN 
		UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, merek = smerek, rak = srak, keterangan = sket, sistempajak = dpajak,
		sistemhargajual = snewhj, dateupd = now(), stokmin = dstokmin, hppsys = shppsys 
		WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, rak = srak, keterangan = sket, sistempajak = dpajak,
		sistemhargajual = snewhj, dateupd = now(), stokmin = dstokmin, hppsys = shppsys 
		WHERE (kodeitem = skodeitem);
	END IF;

	IF (ssupplier <> '') THEN 
		UPDATE tbl_item SET supplier1 = ssupplier WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET supplier1 = null WHERE (kodeitem = skodeitem);
	END IF;
	
	UPDATE tbl_item SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	UPDATE tbl_itemsatuanjml SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);


	IF (sjenispajak <> '') THEN 
		UPDATE tbl_item SET jenis_pajak = sjenispajak WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET jenis_pajak = null WHERE (kodeitem = skodeitem);
	END IF;
	
RETURN 0;

END;
$$;


ALTER FUNCTION public.update_hj_tip_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, snewhj character varying, sket character varying, dstokmin numeric, shppsys character varying, ssupplier character varying, dpajak numeric, sjenispajak character varying) OWNER TO sysi5adm;

--
-- Name: update_hj_tip_2(character varying, character varying, character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, character varying, numeric, character varying, character varying, numeric, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_hj_tip_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, snewhj character varying, sket character varying, dstokmin numeric, shppsys character varying, ssupplier character varying, dpajak numeric, sjenispajak character varying, sbrgjasa_refcode character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
   DECLARE sid VARCHAR;

BEGIN	

	-- update cok 2016-08-09 : tabah date update --

	IF (smerek <> '') THEN 
		UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, merek = smerek, rak = srak, keterangan = sket, sistempajak = dpajak,
		sistemhargajual = snewhj, dateupd = now(), stokmin = dstokmin, hppsys = shppsys 
		WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, rak = srak, keterangan = sket, sistempajak = dpajak,
		sistemhargajual = snewhj, dateupd = now(), stokmin = dstokmin, hppsys = shppsys 
		WHERE (kodeitem = skodeitem);
	END IF;

	IF (ssupplier <> '') THEN 
		UPDATE tbl_item SET supplier1 = ssupplier WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET supplier1 = null WHERE (kodeitem = skodeitem);
	END IF;
	
	UPDATE tbl_item SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	UPDATE tbl_itemsatuanjml SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);


	IF (sjenispajak <> '') THEN 
		UPDATE tbl_item SET jenis_pajak = sjenispajak WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET jenis_pajak = null WHERE (kodeitem = skodeitem);
	END IF;
	
	IF (sbrgjasa_refcode <> '') THEN 
		UPDATE tbl_item SET brgjasa_refcode = sbrgjasa_refcode WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET brgjasa_refcode = null WHERE (kodeitem = skodeitem);
	END IF;
	
RETURN 0;

END;
$$;


ALTER FUNCTION public.update_hj_tip_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, snewhj character varying, sket character varying, dstokmin numeric, shppsys character varying, ssupplier character varying, dpajak numeric, sjenispajak character varying, sbrgjasa_refcode character varying) OWNER TO sysi5adm;

--
-- Name: update_hj_tip_2(character varying, character varying, character varying, character varying, character varying, character varying, character varying, character varying, numeric, character varying, character varying, numeric, character varying, character varying, numeric, character varying, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_hj_tip_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, snewhj character varying, sket character varying, dstokmin numeric, shppsys character varying, ssupplier character varying, dpajak numeric, sjenispajak character varying, sbrgjasa_refcode character varying, sopt character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     
   DECLARE sid VARCHAR;

BEGIN	

	-- update cok 2016-08-09 : tabah date update --

	IF (smerek <> '') THEN 
		UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, merek = smerek, rak = srak, keterangan = sket, sistempajak = dpajak,
		sistemhargajual = snewhj, dateupd = now(), stokmin = dstokmin, hppsys = shppsys 
		WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET namaitem = snamaitem, jenis = sjenis, rak = srak, keterangan = sket, sistempajak = dpajak,
		sistemhargajual = snewhj, dateupd = now(), stokmin = dstokmin, hppsys = shppsys 
		WHERE (kodeitem = skodeitem);
	END IF;

	IF (ssupplier <> '') THEN 
		UPDATE tbl_item SET supplier1 = ssupplier WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET supplier1 = null WHERE (kodeitem = skodeitem);
	END IF;
	
	UPDATE tbl_item SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);
	UPDATE tbl_itemsatuanjml SET hargapokok = dhargapokok WHERE (kodeitem = skodeitem) AND (satuan = ssatuan);


	IF (sjenispajak <> '') THEN 
		UPDATE tbl_item SET jenis_pajak = sjenispajak WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET jenis_pajak = null WHERE (kodeitem = skodeitem);
	END IF;
	
	IF (sbrgjasa_refcode <> '') THEN 
		UPDATE tbl_item SET brgjasa_refcode = sbrgjasa_refcode WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET brgjasa_refcode = null WHERE (kodeitem = skodeitem);
	END IF;
	
	IF (sopt <> '') THEN 
		UPDATE tbl_item SET opt = sopt WHERE (kodeitem = skodeitem);
	ELSE
		UPDATE tbl_item SET opt = null WHERE (kodeitem = skodeitem);
	END IF;
	
RETURN 0;

END;
$$;


ALTER FUNCTION public.update_hj_tip_2(skodeitem character varying, skodebar character varying, ssatuan character varying, sdept character varying, snamaitem character varying, sjenis character varying, smerek character varying, srak character varying, dhargapokok numeric, snewhj character varying, sket character varying, dstokmin numeric, shppsys character varying, ssupplier character varying, dpajak numeric, sjenispajak character varying, sbrgjasa_refcode character varying, sopt character varying) OWNER TO sysi5adm;

--
-- Name: update_saldo(numeric, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_saldo(pbulan numeric, ptahun numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     

    -- update 20/8/13 -- : kode item 100char
    DECLARE dsaldo NUMERIC;
    DECLARE skodeitem VARCHAR(100);
    DECLARE skodekantor VARCHAR(50);
    DECLARE recData RECORD;
BEGIN

	-- update --
	UPDATE tbl_itemstok SET stok = 0;

	FOR recData IN (
	
		SELECT kodeitem, kodekantor, akhir 
		FROM tbl_item_rekap 
		WHERE (bulan = pbulan) AND (tahun = ptahun) ORDER BY kodeitem) LOOP

		dsaldo = recData.akhir;
		skodeitem = recData.kodeitem;
		skodekantor = recData.kodekantor;

		UPDATE tbl_itemstok SET stok = dsaldo
		WHERE (kodeitem = skodeitem) AND (kantor = skodekantor);

	END LOOP;
	
	
RETURN 0;

END;
$$;


ALTER FUNCTION public.update_saldo(pbulan numeric, ptahun numeric) OWNER TO sysi5adm;

--
-- Name: update_saldo_clenacrt(timestamp without time zone); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_saldo_clenacrt(tglawal timestamp without time zone) RETURNS numeric
    LANGUAGE plpgsql
    AS $$     



  

    DECLARE dsaldo NUMERIC;

    DECLARE skodeitem VARCHAR(100);

    DECLARE skodekantor VARCHAR(50);

    DECLARE recData RECORD;



		DECLARE recDataKtr RECORD; 



BEGIN



	-- update -- ugi -- 30/03/2015
	-- update -- cok --> merapikan saja



	FOR recDataKtr IN (



		SELECT tbl_kantor.kodekantor 

		FROM tbl_kantor ) LOOP



		skodekantor = recDataKtr.kodekantor;



		UPDATE tbl_itemstok SET stok = 0 WHERE kantor = skodekantor;



		FOR recData IN (

		

			SELECT kodeitem, getstokakhir(kodeitem, skodekantor, tglawal) AS akhir

			FROM tbl_item 

			WHERE (tipe IN ('1','3')) ORDER BY kodeitem) LOOP



			dsaldo = recData.akhir;

			skodeitem = recData.kodeitem;



			UPDATE tbl_itemstok SET stok = dsaldo

			WHERE (kodeitem = skodeitem) AND (kantor = skodekantor);



		END LOOP;



	END LOOP;

	

RETURN 0;



END;





$$;


ALTER FUNCTION public.update_saldo_clenacrt(tglawal timestamp without time zone) OWNER TO sysi5adm;

--
-- Name: update_saldo_perbaikanstok(character varying, timestamp without time zone); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_saldo_perbaikanstok(kodekantor character varying, tglawal timestamp without time zone) RETURNS numeric
    LANGUAGE plpgsql
    AS $$      

    DECLARE dsaldo NUMERIC;

    DECLARE skodeitem VARCHAR(100);

    DECLARE skodekantor VARCHAR(50);

    DECLARE recData RECORD;

BEGIN



	-- update -- ugi -- 17/12/13
	-- update -- cok -- 28/7/15 

	UPDATE tbl_itemstok SET stok = 0 WHERE kantor = kodekantor;



	FOR recData IN (

	

		SELECT kodeitem, getstokakhir(kodeitem, kodekantor, tglawal) AS akhir

		FROM tbl_item 

		WHERE (tipe IN ('1','3')) ORDER BY kodeitem) LOOP



		dsaldo = recData.akhir;

		skodeitem = recData.kodeitem;

		skodekantor = kodekantor;



		UPDATE tbl_itemstok SET stok = dsaldo

		WHERE (kodeitem = skodeitem) AND (kantor = skodekantor);



	END LOOP;

	

	

RETURN 0;



END;





$$;


ALTER FUNCTION public.update_saldo_perbaikanstok(kodekantor character varying, tglawal timestamp without time zone) OWNER TO sysi5adm;

--
-- Name: update_saldo_perbaikanstok_v3(character varying, timestamp without time zone); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION update_saldo_perbaikanstok_v3(kodekantor character varying, tglawal timestamp without time zone) RETURNS numeric
    LANGUAGE plpgsql
    AS $$      

    DECLARE dsaldo NUMERIC;

    DECLARE skodeitem VARCHAR(100);

    DECLARE skodekantor VARCHAR(50);

    DECLARE recData RECORD;

BEGIN
	-- update -- ugi -- 17/12/13
	-- update -- cok -- 28/7/15 
	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --

	UPDATE tbl_itemstok SET stok = 0 WHERE kantor = kodekantor;



	FOR recData IN (

	

		SELECT kodeitem, getstokakhir_v3(kodeitem, kodekantor, tglawal) AS akhir

		FROM tbl_item 

		WHERE (tipe IN ('1','3')) ORDER BY kodeitem) LOOP


		dsaldo = recData.akhir;

		skodeitem = recData.kodeitem;

		skodekantor = kodekantor;

		UPDATE tbl_itemstok SET stok = dsaldo

		WHERE (kodeitem = skodeitem) AND (kantor = skodekantor);

	END LOOP;

RETURN 0;



END;

$$;


ALTER FUNCTION public.update_saldo_perbaikanstok_v3(kodekantor character varying, tglawal timestamp without time zone) OWNER TO sysi5adm;

--
-- Name: updatereturjual(character varying, numeric, character varying, character varying); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION updatereturjual(pkodeitem character varying, pjumlah numeric, psatuan character varying, piddetail character varying) RETURNS numeric
    LANGUAGE plpgsql
    AS $$DECLARE



  ssatuandasar VARCHAR(50);

  dkonversi NUMERIC;

  irecada NUMERIC(5);



BEGIN

	

	--SELECT COUNT(kodeitem) INTO irecada FROM tbl_ikdt

	--WHERE (kodeitem = pkodeitem) AND (iddetail = piddetail);



	irecada = 1;
	dkonversi = 1;


	IF (psatuan <> '' AND pjumlah <> 0) THEN
	

		dkonversi = getjumlahsatuan(pkodeitem, psatuan) * pjumlah;

		IF (irecada > 0) THEN
			UPDATE tbl_ikdt SET jmlretur = COALESCE(jmlretur, 0) + COALESCE(dkonversi,0) WHERE (kodeitem = pkodeitem) AND (iddetail = piddetail);	
		END IF;
	
	END IF;
	
	--RAISE NOTICE 'konversi %, kodeitem %', dkonversi, piddetail;



	



	RETURN dkonversi;



END

$$;


ALTER FUNCTION public.updatereturjual(pkodeitem character varying, pjumlah numeric, psatuan character varying, piddetail character varying) OWNER TO sysi5adm;

--
-- Name: updatereturjual_v3(character varying, numeric, character varying, character varying, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION updatereturjual_v3(pkodeitem character varying, pjumlah numeric, psatuan character varying, piddetail character varying, pkonversi numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$DECLARE

  ssatuandasar VARCHAR(50);
  dkonversi NUMERIC;
  irecada NUMERIC(5);

BEGIN

	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --

	--SELECT COUNT(kodeitem) INTO irecada FROM tbl_ikdt
	--WHERE (kodeitem = pkodeitem) AND (iddetail = piddetail);

	irecada = 1;
	dkonversi = 1;

	IF (psatuan <> '' AND pjumlah <> 0) THEN
	
		-- dkonversi = getjumlahsatuan(pkodeitem, psatuan) * pjumlah;
		dkonversi = pkonversi * pjumlah;
		dkonversi = ROUND(dkonversi, 3); -- FIX 28.08.19

		IF (irecada > 0) THEN
			UPDATE tbl_ikdt SET jmlretur = COALESCE(jmlretur, 0) + COALESCE(dkonversi,0) WHERE (kodeitem = pkodeitem) AND (iddetail = piddetail);	
		END IF;
	
	END IF;
	
	--RAISE NOTICE 'konversi %, kodeitem %', dkonversi, piddetail;

	RETURN dkonversi;



END

$$;


ALTER FUNCTION public.updatereturjual_v3(pkodeitem character varying, pjumlah numeric, psatuan character varying, piddetail character varying, pkonversi numeric) OWNER TO sysi5adm;

--
-- Name: updatestok(character varying, character varying, character varying, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION updatestok(pkodeitem character varying, pkantor character varying, satuan character varying, jumlah numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
  ssatuandasar VARCHAR(50);
  dkonversi NUMERIC;
  irecada NUMERIC(5);
BEGIN

	SELECT COUNT(kodeitem) INTO irecada FROM tbl_itemstok 
	WHERE (kodeitem = pkodeitem) AND (kantor = pkantor);

	dkonversi = getjumlahsatuan(pkodeitem, satuan) * jumlah;

	IF (irecada > 0) THEN
		UPDATE tbl_itemstok SET stok = stok + dkonversi WHERE (kodeitem = pkodeitem) AND (kantor = pkantor);
	ELSE
		INSERT INTO tbl_itemstok VALUES(pkodeitem, pkantor,dkonversi);
	END IF;
	
	RETURN dkonversi;
	
END;

$$;


ALTER FUNCTION public.updatestok(pkodeitem character varying, pkantor character varying, satuan character varying, jumlah numeric) OWNER TO sysi5adm;

--
-- Name: updatestok2(character varying, character varying, character varying, numeric, character varying, character varying, numeric); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION updatestok2(pkodeitem character varying, pkantor_old character varying, satuan_old character varying, jumlah_old numeric, pkantor_new character varying, satuan_new character varying, jumlah_new numeric) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
	dRes NUMERIC;
BEGIN

	SELECT updatestok(pkodeitem, pkantor_old, satuan_old, jumlah_old) INTO dRes;
	SELECT updatestok(pkodeitem, pkantor_new, satuan_new, jumlah_new) INTO dRes;

	RETURN 0;	
END;

 $$;


ALTER FUNCTION public.updatestok2(pkodeitem character varying, pkantor_old character varying, satuan_old character varying, jumlah_old numeric, pkantor_new character varying, satuan_new character varying, jumlah_new numeric) OWNER TO sysi5adm;

--
-- Name: updatestok2_v2(character varying, character varying, character varying, numeric, numeric, character varying, character varying, numeric, numeric, boolean); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION updatestok2_v2(pkodeitem character varying, pkantor_old character varying, satuan_old character varying, jumlah_old numeric, jmlkonversi_old numeric, pkantor_new character varying, satuan_new character varying, jumlah_new numeric, jmlkonversi_new numeric, pcekstok boolean) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
	dRes NUMERIC;
BEGIN

	SELECT updatestok_v2(pkodeitem, pkantor_old, satuan_old, jumlah_old, jmlkonversi_old, false) INTO dRes;
	SELECT updatestok_v2(pkodeitem, pkantor_new, satuan_new, jumlah_new, jmlkonversi_new, pcekstok) INTO dRes;

	RETURN 0;	
END;

 $$;


ALTER FUNCTION public.updatestok2_v2(pkodeitem character varying, pkantor_old character varying, satuan_old character varying, jumlah_old numeric, jmlkonversi_old numeric, pkantor_new character varying, satuan_new character varying, jumlah_new numeric, jmlkonversi_new numeric, pcekstok boolean) OWNER TO sysi5adm;

--
-- Name: updatestok2_v3(character varying, character varying, character varying, numeric, numeric, character varying, character varying, numeric, numeric, boolean); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION updatestok2_v3(pkodeitem character varying, pkantor_old character varying, satuan_old character varying, jumlah_old numeric, jmlkonversi_old numeric, pkantor_new character varying, satuan_new character varying, jumlah_new numeric, jmlkonversi_new numeric, pcekstok boolean) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
	dRes NUMERIC;
BEGIN

	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --

	SELECT updatestok_v3(pkodeitem, pkantor_old, satuan_old, jumlah_old, jmlkonversi_old, false) INTO dRes;
	SELECT updatestok_v3(pkodeitem, pkantor_new, satuan_new, jumlah_new, jmlkonversi_new, pcekstok) INTO dRes;

	RETURN 0;	
END;

 $$;


ALTER FUNCTION public.updatestok2_v3(pkodeitem character varying, pkantor_old character varying, satuan_old character varying, jumlah_old numeric, jmlkonversi_old numeric, pkantor_new character varying, satuan_new character varying, jumlah_new numeric, jmlkonversi_new numeric, pcekstok boolean) OWNER TO sysi5adm;

--
-- Name: updatestok3_v2(character varying, character varying, character varying, numeric, numeric, boolean, character varying, character varying, numeric, numeric, boolean); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION updatestok3_v2(pkodeitem character varying, pkantor_old character varying, satuan_old character varying, jumlah_old numeric, jmlkonversi_old numeric, pcekstok1 boolean, pkantor_new character varying, satuan_new character varying, jumlah_new numeric, jmlkonversi_new numeric, pcekstok2 boolean) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
	dRes NUMERIC;
BEGIN

	SELECT updatestok_v2(pkodeitem, pkantor_old, satuan_old, jumlah_old, jmlkonversi_old, pcekstok1) INTO dRes;
	SELECT updatestok_v2(pkodeitem, pkantor_new, satuan_new, jumlah_new, jmlkonversi_new, pcekstok2) INTO dRes;

	RETURN 0;	
END;

 $$;


ALTER FUNCTION public.updatestok3_v2(pkodeitem character varying, pkantor_old character varying, satuan_old character varying, jumlah_old numeric, jmlkonversi_old numeric, pcekstok1 boolean, pkantor_new character varying, satuan_new character varying, jumlah_new numeric, jmlkonversi_new numeric, pcekstok2 boolean) OWNER TO sysi5adm;

--
-- Name: updatestok3_v3(character varying, character varying, character varying, numeric, numeric, boolean, character varying, character varying, numeric, numeric, boolean); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION updatestok3_v3(pkodeitem character varying, pkantor_old character varying, satuan_old character varying, jumlah_old numeric, jmlkonversi_old numeric, pcekstok1 boolean, pkantor_new character varying, satuan_new character varying, jumlah_new numeric, jmlkonversi_new numeric, pcekstok2 boolean) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
	dRes NUMERIC;
BEGIN

	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --

	SELECT updatestok_v3(pkodeitem, pkantor_old, satuan_old, jumlah_old, jmlkonversi_old, pcekstok1) INTO dRes;
	SELECT updatestok_v3(pkodeitem, pkantor_new, satuan_new, jumlah_new, jmlkonversi_new, pcekstok2) INTO dRes;

	RETURN 0;	
END;

 $$;


ALTER FUNCTION public.updatestok3_v3(pkodeitem character varying, pkantor_old character varying, satuan_old character varying, jumlah_old numeric, jmlkonversi_old numeric, pcekstok1 boolean, pkantor_new character varying, satuan_new character varying, jumlah_new numeric, jmlkonversi_new numeric, pcekstok2 boolean) OWNER TO sysi5adm;

--
-- Name: updatestok_v2(character varying, character varying, character varying, numeric, numeric, boolean); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION updatestok_v2(pkodeitem character varying, pkantor character varying, psatuan character varying, pjumlah numeric, pjmlkonversi numeric, pcekstok boolean) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
  ssatuandasar VARCHAR(50);
  dkonversi NUMERIC;
  irecada NUMERIC(5);
  jmlstok NUMERIC;
BEGIN

	SELECT COUNT(kodeitem) INTO irecada FROM tbl_itemstok 
	WHERE (kodeitem = pkodeitem) AND (kantor = pkantor);

	dkonversi = getjumlahsatuan(pkodeitem, psatuan) * pjumlah;
	--dkonversi = pjmlkonversi * pjumlah; // untuk versi berikutnya --

	IF (pcekstok = true) THEN
		SELECT SUM(stok) INTO jmlstok 
		FROM tbl_itemstok  
		WHERE (kodeitem = pkodeitem) AND (kantor = pkantor); 

		IF ((jmlstok + dkonversi) < 0) THEN 
			RAISE 'UPST01 = Maaf Stok Item : % tidak cukup. ' , pkodeitem; 
		END IF;	
	END IF;

	IF (irecada > 0) THEN
		UPDATE tbl_itemstok SET stok = stok + dkonversi WHERE (kodeitem = pkodeitem) AND (kantor = pkantor);
	ELSE
		INSERT INTO tbl_itemstok VALUES(pkodeitem, pkantor, dkonversi);
	END IF;
	
	RETURN dkonversi;
	
END;

$$;


ALTER FUNCTION public.updatestok_v2(pkodeitem character varying, pkantor character varying, psatuan character varying, pjumlah numeric, pjmlkonversi numeric, pcekstok boolean) OWNER TO sysi5adm;

--
-- Name: updatestok_v3(character varying, character varying, character varying, numeric, numeric, boolean); Type: FUNCTION; Schema: public; Owner: sysi5adm
--

CREATE FUNCTION updatestok_v3(pkodeitem character varying, pkantor character varying, psatuan character varying, pjumlah numeric, pjmlkonversi numeric, pcekstok boolean) RETURNS numeric
    LANGUAGE plpgsql
    AS $$
DECLARE
  ssatuandasar VARCHAR(50);
  dkonversi NUMERIC;
  irecada NUMERIC(5);
  jmlstok NUMERIC;
BEGIN

	-- UPDATE: #U1 22.04.19 aktifkan jmlkonversi --

	SELECT COUNT(kodeitem) INTO irecada FROM tbl_itemstok 
	WHERE (kodeitem = pkodeitem) AND (kantor = pkantor);

	-- dkonversi = getjumlahsatuan(pkodeitem, psatuan) * pjumlah; -- versi lama
	dkonversi = pjmlkonversi * pjumlah; -- untuk versi berikutnya // 08.04.19
	dkonversi = ROUND(dkonversi, 3);


	IF (pcekstok = true) THEN
		SELECT SUM(stok) INTO jmlstok 
		FROM tbl_itemstok  
		WHERE (kodeitem = pkodeitem) AND (kantor = pkantor); 

		IF ((jmlstok + dkonversi) < 0) THEN 
			RAISE 'UPST01 = Maaf Stok Item : % tidak cukup. ' , pkodeitem; 
		END IF;	
	END IF;

	IF (irecada > 0) THEN
		UPDATE tbl_itemstok SET stok = stok + dkonversi WHERE (kodeitem = pkodeitem) AND (kantor = pkantor);
	ELSE
		INSERT INTO tbl_itemstok VALUES(pkodeitem, pkantor, dkonversi);
	END IF;
	
	RETURN dkonversi;
	
END;

$$;


ALTER FUNCTION public.updatestok_v3(pkodeitem character varying, pkantor character varying, psatuan character varying, pjumlah numeric, pjmlkonversi numeric, pcekstok boolean) OWNER TO sysi5adm;

SET default_tablespace = '';

SET default_with_oids = false;

--
-- Name: tbl_acc_sa; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_acc_sa (
    kodeacc character varying(30) NOT NULL,
    tanggal date,
    matauang character varying(20),
    rate numeric(35,20) DEFAULT 0,
    jumlah numeric(20,3) DEFAULT 0,
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp without time zone
);


ALTER TABLE tbl_acc_sa OWNER TO sysi5adm;

SET default_with_oids = true;

--
-- Name: tbl_acc_tmplrnr; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_acc_tmplrnr (
    kodeacc character varying(50),
    urut integer DEFAULT 0,
    tipeacc character varying(5),
    sub1 character varying(100),
    sub2 character varying(100),
    sub3 character varying(100),
    sub4 character varying(100),
    sub5 character varying(100),
    sub6 character varying(100),
    nilai numeric(35,20),
    setsub integer,
    usergen character varying(50)
);


ALTER TABLE tbl_acc_tmplrnr OWNER TO sysi5adm;

SET default_with_oids = false;

--
-- Name: tbl_accdepositdt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_accdepositdt (
    iddetail character varying(150) NOT NULL,
    nobaris integer,
    notransaksi character varying(50),
    kodeacc character varying(30),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    jumlah numeric(20,3) DEFAULT 0,
    dateupd timestamp(6) without time zone
);


ALTER TABLE tbl_accdepositdt OWNER TO sysi5adm;

--
-- Name: tbl_accdeposithd; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_accdeposithd (
    notransaksi character varying(50) NOT NULL,
    kodekantor character varying(50),
    kodeacc character varying(30),
    kodeaccto character varying(30),
    tanggal timestamp(6) without time zone,
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    tipe character varying(30),
    jumlah numeric(20,3) DEFAULT 0,
    keterangan text,
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp(6) without time zone,
    shiftkerja character varying(20),
    kodesupel character varying(50),
    tipetrs character varying(30),
    bc_trf_sts boolean DEFAULT false,
    userizin character varying(50)
);


ALTER TABLE tbl_accdeposithd OWNER TO sysi5adm;

--
-- Name: tbl_accjurnal; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_accjurnal (
    iddetail character varying(150) NOT NULL,
    nourut integer,
    tipeinput character varying(5),
    notransaksi character varying(150),
    tanggal timestamp without time zone,
    kodeacc character varying(30),
    jenis character varying(20),
    keterangan text,
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    jumlah numeric(35,20) DEFAULT 0,
    posisi character varying(5),
    debet numeric(35,20) DEFAULT 0,
    kredit numeric(35,20) DEFAULT 0,
    kantor character varying(50),
    modul character varying(20),
    kategori_kas character varying(20),
    kasbank boolean
);


ALTER TABLE tbl_accjurnal OWNER TO sysi5adm;

--
-- Name: tbl_acckasdt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_acckasdt (
    iddetail character varying(150) NOT NULL,
    nobaris integer,
    notransaksi character varying(50),
    kodeacc character varying(30),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    jumlah numeric(20,3) DEFAULT 0,
    dateupd timestamp without time zone,
    keterangan text,
    kategori_kas character varying(20),
    kasbank boolean
);


ALTER TABLE tbl_acckasdt OWNER TO sysi5adm;

--
-- Name: tbl_acckashd; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_acckashd (
    notransaksi character varying(50) NOT NULL,
    kodekantor character varying(50),
    kodeacc character varying(30),
    kodeaccto character varying(30),
    tanggal timestamp without time zone,
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    tipe character varying(30),
    jumlah numeric(20,3) DEFAULT 0,
    subtotal numeric(20,3) DEFAULT 0,
    keterangan text,
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp without time zone,
    shiftkerja character varying(20),
    bc_trf_sts boolean DEFAULT false,
    kategori_kas character varying(20),
    userizin character varying(50)
);


ALTER TABLE tbl_acckashd OWNER TO sysi5adm;

SET default_with_oids = true;

--
-- Name: tbl_acctmpns; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_acctmpns (
    kodeacc character varying(30),
    kelompok character varying(5),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    rdebet numeric(20,3) DEFAULT 0,
    rkredit numeric(20,3) DEFAULT 0,
    debet numeric(20,3) DEFAULT 0,
    kredit numeric(20,3) DEFAULT 0,
    pdebet numeric(20,3) DEFAULT 0,
    pkredit numeric(20,3) DEFAULT 0,
    tdebet numeric(20,3) DEFAULT 0,
    tkredit numeric(20,3) DEFAULT 0,
    lrdebet numeric(20,3) DEFAULT 0,
    lrkredit numeric(20,3) DEFAULT 0,
    ndebet numeric(20,3) DEFAULT 0,
    nkredit numeric(20,3) DEFAULT 0,
    usergen character varying(50)
);


ALTER TABLE tbl_acctmpns OWNER TO sysi5adm;

SET default_with_oids = false;

--
-- Name: tbl_alamatkirim; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_alamatkirim (
    id character varying(150) NOT NULL,
    kode_supel character varying(50),
    kontak character varying(150),
    alamat character varying(200),
    kota character varying(100),
    telepon character varying(200),
    kotatujuan character varying(100),
    kodekantor character varying(50),
    subwilasal character varying(100),
    subwiltujuan character varying(100),
    provinsi_asal character varying(50),
    provinsi_tujuan character varying(50),
    id_provinsi_asal character varying(50),
    id_provinsi_tujuan character varying(50),
    id_kota_asal character varying(50),
    id_kota_tujuan character varying(50),
    id_kecamatan_asal character varying(50),
    id_kecamatan_tujuan character varying(50)
);


ALTER TABLE tbl_alamatkirim OWNER TO sysi5adm;

--
-- Name: tbl_bank; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_bank (
    kodebank character varying(30) NOT NULL,
    namabank character varying(100),
    acc_kd character varying(30),
    acc_kk character varying(30)
);


ALTER TABLE tbl_bank OWNER TO sysi5adm;

--
-- Name: tbl_byrhutangdt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_byrhutangdt (
    iddetail character varying(150) NOT NULL,
    notransaksi character varying(50),
    notrsmasuk character varying(50),
    tipe character varying(20),
    matauang character varying(50),
    ratetrs numeric(35,20) DEFAULT 0,
    jmlkredit numeric(20,3) DEFAULT 0,
    krd_jml_pot numeric(20,3) DEFAULT 0,
    krd_total numeric(20,3) DEFAULT 0,
    krd_jml_byr numeric(20,3) DEFAULT 0,
    dateupd timestamp without time zone
);


ALTER TABLE tbl_byrhutangdt OWNER TO sysi5adm;

--
-- Name: tbl_byrhutanghd; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_byrhutanghd (
    notransaksi character varying(50) NOT NULL,
    kodekantor character varying(50),
    tanggal timestamp without time zone,
    tipe character varying(20),
    kodesupel character varying(50),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    totalbayar numeric(20,3) DEFAULT 0,
    totalpotongan numeric(20,3),
    acc_bayar character varying(30),
    acc_pot character varying(30),
    carabayar character varying(5) DEFAULT 'TN'::character varying,
    byr_krd_jt timestamp without time zone,
    nomor character varying(50),
    keterangan text,
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp without time zone,
    shiftkerja character varying(20),
    stslunas boolean DEFAULT false,
    tgllunas_cbg timestamp(0) without time zone,
    bc_trf_sts boolean DEFAULT false,
    userizin character varying(50)
);


ALTER TABLE tbl_byrhutanghd OWNER TO sysi5adm;

--
-- Name: tbl_byrhutangitem; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_byrhutangitem (
    iddetail character varying(150),
    iddetailitem character varying(150),
    notransaksi character varying(50),
    kodeitem character varying(100),
    jmlretur numeric(20,3),
    jmllaku numeric(20,3)
);


ALTER TABLE tbl_byrhutangitem OWNER TO sysi5adm;

--
-- Name: tbl_byrhutangkonsidt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_byrhutangkonsidt (
    iddetail character varying(150) NOT NULL,
    notransaksi character varying(50),
    notrsmasuk character varying(50),
    tipe character varying(20),
    matauang character varying(50),
    ratetrs numeric(35,20) DEFAULT 0,
    jmlkredit numeric(20,3) DEFAULT 0,
    krd_jml_pot numeric(20,3) DEFAULT 0,
    krd_total numeric(20,3) DEFAULT 0,
    krd_jml_byr numeric(20,3) DEFAULT 0,
    dateupd timestamp(6) without time zone
);


ALTER TABLE tbl_byrhutangkonsidt OWNER TO sysi5adm;

--
-- Name: tbl_byrhutangkonsihd; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_byrhutangkonsihd (
    notransaksi character varying(50) NOT NULL,
    kodekantor character varying(50),
    tanggal timestamp(6) without time zone,
    tipe character varying(20),
    kodesupel character varying(50),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    totalbayar numeric(20,3) DEFAULT 0,
    totalpotongan numeric(20,3),
    acc_bayar character varying(30),
    acc_pot character varying(30),
    carabayar character varying(5) DEFAULT 'TN'::character varying,
    byr_krd_jt timestamp(6) without time zone,
    nomor character varying(50),
    keterangan text,
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp(6) without time zone,
    shiftkerja character varying(20),
    stslunas boolean DEFAULT false,
    xx numeric(20,3),
    tgllunas_cbg timestamp(0) without time zone,
    bc_trf_sts boolean DEFAULT false,
    userizin character varying(50)
);


ALTER TABLE tbl_byrhutangkonsihd OWNER TO sysi5adm;

--
-- Name: tbl_byrkomisislsdt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_byrkomisislsdt (
    iddetail character varying(150) NOT NULL,
    notransaksi character varying(50),
    notrsmasuk character varying(50),
    tipe character varying(20),
    matauang character varying(50),
    ratetrs numeric(35,20) DEFAULT 0,
    jmlkredit numeric(20,3) DEFAULT 0,
    krd_jml_pot numeric(20,3) DEFAULT 0,
    krd_total numeric(20,3) DEFAULT 0,
    krd_jml_byr numeric(20,3) DEFAULT 0,
    dateupd timestamp(6) without time zone,
    kodesupel character varying(50)
);


ALTER TABLE tbl_byrkomisislsdt OWNER TO sysi5adm;

--
-- Name: tbl_byrkomisislshd; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_byrkomisislshd (
    notransaksi character varying(50) NOT NULL,
    kodekantor character varying(50),
    tanggal timestamp(6) without time zone,
    tipe character varying(20),
    kodesupel character varying(50),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    totalbayar numeric(20,3) DEFAULT 0,
    acc_bayar character varying(30),
    acc_komisi_sales character varying(30),
    carabayar character varying(5) DEFAULT 'TN'::character varying,
    byr_krd_jt timestamp(6) without time zone,
    nomor character varying(50),
    keterangan text,
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp(6) without time zone,
    shiftkerja character varying(20),
    stslunas boolean DEFAULT false,
    periodetgl1 timestamp(6) without time zone,
    periodetgl2 timestamp(6) without time zone,
    tgllunas_cbg timestamp(0) without time zone,
    bc_trf_sts boolean DEFAULT false,
    userizin character varying(50)
);


ALTER TABLE tbl_byrkomisislshd OWNER TO sysi5adm;

--
-- Name: tbl_byrpiutangdt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_byrpiutangdt (
    iddetail character varying(150) NOT NULL,
    notransaksi character varying(50),
    notrsmasuk character varying(50),
    tipe character varying(20),
    matauang character varying(50),
    ratetrs numeric(35,20) DEFAULT 0,
    jmlkredit numeric(20,3) DEFAULT 0,
    krd_jml_pot numeric(20,3) DEFAULT 0,
    krd_total numeric(20,3) DEFAULT 0,
    krd_jml_byr numeric(20,3) DEFAULT 0,
    dateupd timestamp without time zone
);


ALTER TABLE tbl_byrpiutangdt OWNER TO sysi5adm;

--
-- Name: tbl_byrpiutanghd; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_byrpiutanghd (
    notransaksi character varying(50) NOT NULL,
    kodekantor character varying(50),
    tanggal timestamp without time zone,
    tipe character varying(20),
    kodesupel character varying(50),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    totalbayar numeric(20,3) DEFAULT 0,
    totalpotongan numeric(20,3),
    acc_bayar character varying(30),
    acc_pot character varying(30),
    carabayar character varying(5) DEFAULT 'TN'::character varying,
    byr_krd_jt timestamp without time zone,
    nomor character varying(50),
    keterangan text,
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp without time zone,
    shiftkerja character varying(20),
    stslunas boolean DEFAULT false,
    tgllunas_cbg timestamp(0) without time zone,
    bc_trf_sts boolean DEFAULT false,
    userizin character varying(50)
);


ALTER TABLE tbl_byrpiutanghd OWNER TO sysi5adm;

--
-- Name: tbl_byrpiutangkonsidt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_byrpiutangkonsidt (
    iddetail character varying(150) NOT NULL,
    notransaksi character varying(50),
    notrsmasuk character varying(50),
    tipe character varying(5),
    matauang character varying(50),
    ratetrs numeric(35,20) DEFAULT 0,
    jmlkredit numeric(20,3) DEFAULT 0,
    krd_jml_pot numeric(20,3) DEFAULT 0,
    krd_total numeric(20,3) DEFAULT 0,
    krd_jml_byr numeric(20,3) DEFAULT 0,
    dateupd timestamp(6) without time zone
);


ALTER TABLE tbl_byrpiutangkonsidt OWNER TO sysi5adm;

--
-- Name: tbl_byrpiutangkonsihd; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_byrpiutangkonsihd (
    notransaksi character varying(50) NOT NULL,
    kodekantor character varying(50),
    tanggal timestamp(6) without time zone,
    tipe character varying(5),
    kodesupel character varying(50),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    totalbayar numeric(20,3) DEFAULT 0,
    totalpotongan numeric(20,3),
    acc_bayar character varying(30),
    acc_pot character varying(30),
    carabayar character varying(5) DEFAULT 'TN'::character varying,
    byr_krd_jt timestamp(6) without time zone,
    nomor character varying(50),
    keterangan text,
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp(6) without time zone,
    shiftkerja character varying(20),
    stslunas boolean DEFAULT false,
    tgllunas_cbg timestamp(0) without time zone,
    bc_trf_sts boolean DEFAULT false,
    userizin character varying(50)
);


ALTER TABLE tbl_byrpiutangkonsihd OWNER TO sysi5adm;

SET default_with_oids = true;

--
-- Name: tbl_conf; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_conf (
    confname character varying(50) NOT NULL,
    confvalue character varying(254),
    confblob bytea
);


ALTER TABLE tbl_conf OWNER TO sysi5adm;

SET default_with_oids = false;

--
-- Name: tbl_emoney; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_emoney (
    kodeprod character varying(30) NOT NULL,
    namaprod character varying(100),
    acc_prod character varying(30)
);


ALTER TABLE tbl_emoney OWNER TO sysi5adm;

--
-- Name: tbl_formatnosp; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_formatnosp (
    trid character varying(5) NOT NULL,
    nomor bigint,
    slot1 character varying(10),
    slot2 character varying(10),
    slot3 character varying(10),
    sep1 character varying(2),
    sep2 character varying(2),
    numdgt integer,
    lastnom character varying(200)
);


ALTER TABLE tbl_formatnosp OWNER TO sysi5adm;

--
-- Name: tbl_formatnotr; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_formatnotr (
    trid character varying(10) NOT NULL,
    nomor bigint DEFAULT (0)::bigint,
    slot1 character varying(10),
    slot2 character varying(10),
    slot3 character varying(10),
    slot4 character varying(10),
    slot5 character varying(10),
    sep1 character varying(2),
    sep2 character varying(2),
    sep3 character varying(2),
    sep4 character varying(2),
    resetid character varying(10),
    numdgt integer DEFAULT 0,
    notransaksi character varying(50),
    kantor character varying(50) NOT NULL,
    lastgen timestamp(0) without time zone
);


ALTER TABLE tbl_formatnotr OWNER TO sysi5adm;

SET default_with_oids = true;

--
-- Name: tbl_hupi_sa; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_hupi_sa (
    kodesupel character varying(50),
    tanggal timestamp without time zone,
    kode_acc character varying(30),
    kodemu character varying(50),
    jumlah numeric(20,3),
    tipe character varying(20),
    tipetrs character varying(20)
);


ALTER TABLE tbl_hupi_sa OWNER TO sysi5adm;

SET default_with_oids = false;

--
-- Name: tbl_ikdt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_ikdt (
    iddetail character varying(150) NOT NULL,
    nobaris integer DEFAULT 0,
    notransaksi character varying(50),
    kodeitem character varying(100),
    jumlah numeric(35,20) DEFAULT 0,
    jmlpesan numeric(35,20) DEFAULT 0,
    satuan character varying(50),
    harga numeric(35,20) DEFAULT 0,
    potongan numeric(35,20) DEFAULT 0,
    potongan2 numeric(35,20) DEFAULT 0,
    potongan3 numeric(35,20) DEFAULT 0,
    potongan4 numeric(35,20) DEFAULT 0,
    total numeric(20,3) DEFAULT 0,
    pajak numeric(20,3) DEFAULT 0,
    jmlrmasuk numeric(20,3) DEFAULT 0,
    jmlkeluar numeric(20,3) DEFAULT 0,
    jmlrkeluar numeric(20,3) DEFAULT 0,
    jmlsisa numeric(20,3) DEFAULT 0,
    jmlkonsibayar numeric(20,3) DEFAULT 0,
    idorder character varying(150),
    dateupd timestamp without time zone,
    idtrsretur character varying(150),
    jmlretur numeric(20,3) DEFAULT 0,
    detinfo text,
    notrsretur character varying(100),
    potpiutang numeric(50,3),
    jmlkonversi numeric(50,3) DEFAULT 0,
    jmlterimajadi numeric(20,3) DEFAULT 0,
    sistemhargajual character varying(1),
    tipepromo character varying(15) DEFAULT 'N'::character varying,
    jmlgratis numeric(20,3) DEFAULT 0,
    itempromo character varying(100),
    satuanpromo character varying(50),
    hppdasar numeric(35,20) DEFAULT 0,
    tebus boolean DEFAULT false,
    tglexp timestamp(6) without time zone,
    kodeprod character varying(100),
    jenis_pajak character varying(10),
    taxppnbm numeric(20,3)
);


ALTER TABLE tbl_ikdt OWNER TO sysi5adm;

--
-- Name: tbl_ikhd; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_ikhd (
    notransaksi character varying(50) NOT NULL,
    kodekantor character varying(50),
    kantordari character varying(50),
    tanggal timestamp without time zone,
    tipe character varying(20),
    notrsorder character varying(50),
    kodesupel character varying(50),
    kodesales character varying(50),
    kodesales2 character varying(50),
    kodesales3 character varying(50),
    kodesales4 character varying(50),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    keterangan text,
    totalitem numeric(20,3) DEFAULT 0,
    totalitempesan numeric(20,3) DEFAULT 0,
    subtotal numeric(20,3) DEFAULT 0,
    potfaktur numeric(25,10) DEFAULT 0,
    pajak numeric(20,3) DEFAULT 0,
    biayalain numeric(20,3) DEFAULT 0,
    dppesanan numeric(20,3) DEFAULT 0,
    prpajak numeric(10,3) DEFAULT 0,
    totalakhir numeric(20,3) DEFAULT 0,
    carabayar character varying(20),
    jmltunai numeric(20,3) DEFAULT 0,
    jmlkredit numeric(20,3) DEFAULT 0,
    jmldebit numeric(20,3) DEFAULT 0,
    jmlkk numeric(20,3) DEFAULT 0,
    komisi1 numeric(20,3) DEFAULT 0,
    komisi2 numeric(20,3) DEFAULT 0,
    komisi3 numeric(20,3) DEFAULT 0,
    komisi4 numeric(20,3) DEFAULT 0,
    notrsretur character varying(100),
    ppn character varying(30),
    totalkotagih numeric(20,3) DEFAULT 0,
    acc_potongan character varying(30),
    acc_pajak character varying(30),
    acc_biayalain character varying(30),
    acc_tunai character varying(30),
    acc_kredit character varying(30),
    acc_sales character varying(30),
    acc_hpp character varying(30),
    acc_debit character varying(30),
    acc_kk character varying(30),
    acc_deposit character varying(30),
    acc_sales_hut character varying(30),
    acc_biaya_pot character varying(30),
    acc_dppesanan character varying(30),
    acc_beda_cab character varying(30),
    byr_krd_jt timestamp without time zone,
    byr_krd_no character varying(30),
    byr_debit_bank character varying(30),
    byr_kk_bank character varying(30),
    byr_debit_no character varying(100),
    byr_kk_no character varying(100),
    krd_jml_pot numeric(20,3) DEFAULT 0,
    krd_jml_byr numeric(20,3) DEFAULT 0,
    potnomfaktur numeric(20,3) DEFAULT 0,
    jmldeposit numeric(20,3) DEFAULT 0,
    point_ik numeric(20,3) DEFAULT 0,
    point_sts integer DEFAULT 0,
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp without time zone,
    tanggal_sa date,
    biaya_msk_total boolean,
    compname character varying(255),
    shiftkerja character varying(20),
    nofp character varying(100),
    byr_komisi1 boolean,
    byr_komisi2 boolean,
    byr_komisi3 boolean,
    byr_komisi4 boolean,
    point_notrans character varying(50),
    totalterimajadi numeric(20,3) DEFAULT 0,
    ak_kotatujuan character varying(100),
    opsikirim character varying(5) DEFAULT 1,
    bc_trf_sts boolean DEFAULT false,
    ambilnomor character varying(50),
    jumlah_cetak numeric(5,3) DEFAULT 0,
    status_online boolean DEFAULT false,
    compname_online character varying(255),
    user_online character varying(50),
    mode_retur character varying(5),
    jmlemoney numeric(20,3) DEFAULT 0,
    byr_emoney_no character varying(100),
    byr_emoney_prod character varying(30),
    acc_emoney character varying(30),
    selisihpembulatan numeric(20,3) DEFAULT 0,
    acc_pend_pembulatan character varying(30),
    kodevoucher character varying(50),
    opsikembalian character varying(5),
    jmlopkembali numeric(20,3),
    acc_donasi character varying(30),
    krd_jml_byr_ls numeric(20,3) DEFAULT 0,
    krd_jml_pot_ls numeric(20,3) DEFAULT 0,
    jenis_pajak character varying(10),
    trxcode character varying(10),
    addinfo character varying(10),
    customdoc text,
    refdesc text,
    facilitystamp character varying(10),
    customdocmonthyear character varying(10),
    biaya_msk_total2 character varying(10),
    userizin character varying(50),
    prpajakppnbm numeric(10,3),
    pajakppnbm numeric(20,3),
    prpajakpph23 numeric(10,3),
    pajakpph23 numeric(20,3),
    acc_pajakppnbm character varying(30),
    acc_pajakpph23 character varying(30)
);


ALTER TABLE tbl_ikhd OWNER TO sysi5adm;

--
-- Name: COLUMN tbl_ikhd.acc_potongan; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_ikhd.acc_potongan IS 'POTONGAN';


--
-- Name: COLUMN tbl_ikhd.acc_pajak; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_ikhd.acc_pajak IS 'PAJAK';


--
-- Name: COLUMN tbl_ikhd.acc_biayalain; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_ikhd.acc_biayalain IS 'BIAYA';


--
-- Name: COLUMN tbl_ikhd.acc_tunai; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_ikhd.acc_tunai IS 'BAYAR TUNAI';


--
-- Name: COLUMN tbl_ikhd.acc_kredit; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_ikhd.acc_kredit IS 'BAYAR KREDIT';


--
-- Name: COLUMN tbl_ikhd.acc_sales; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_ikhd.acc_sales IS 'SALES';


--
-- Name: COLUMN tbl_ikhd.acc_deposit; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_ikhd.acc_deposit IS 'BAYAR DEPOSIT';


--
-- Name: COLUMN tbl_ikhd.acc_sales_hut; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_ikhd.acc_sales_hut IS 'HUTANG SALES';


--
-- Name: tbl_ikrakitan; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_ikrakitan (
    iddetail character varying(150) NOT NULL,
    iddetailtrs character varying(150),
    notransaksi character varying(50),
    tipe character varying(20),
    kodeitem character varying(100),
    kodeitemrakitan character varying(100),
    jumlah numeric(20,3) DEFAULT 0,
    satuan character varying(50),
    harga numeric(20,3) DEFAULT 0,
    total numeric(20,3) DEFAULT 0,
    jumlahtrs numeric(20,3) DEFAULT 0,
    satuantrs character varying(50),
    dateupd timestamp without time zone,
    jenisrakit character varying(20),
    totalhppitem numeric(20,3) DEFAULT 0,
    jmlkonversi numeric(50,3) DEFAULT 0,
    hppdasar numeric(35,20) DEFAULT 0
);


ALTER TABLE tbl_ikrakitan OWNER TO sysi5adm;

--
-- Name: tbl_imdt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_imdt (
    iddetail character varying(150) NOT NULL,
    nobaris integer DEFAULT 0,
    notransaksi character varying(50),
    kodeitem character varying(100),
    jumlah numeric(35,20) DEFAULT 0,
    jmlpesan numeric(35,20) DEFAULT 0,
    satuan character varying(50),
    harga numeric(35,20) DEFAULT 0,
    potongan numeric(35,20) DEFAULT 0,
    total numeric(20,3) DEFAULT 0,
    pajak numeric(20,3) DEFAULT 0,
    hargadsr numeric(20,3) DEFAULT 0,
    satuandsr character varying(50),
    jmlmasuk numeric(20,3) DEFAULT 0,
    jmlrmasuk numeric(20,3) DEFAULT 0,
    jmlkeluar numeric(20,3) DEFAULT 0,
    jmlrkeluar numeric(20,3) DEFAULT 0,
    jmlsisa numeric(20,3) DEFAULT 0,
    jmlkonsibayar numeric(20,3) DEFAULT 0,
    jmlretur numeric(20,3) DEFAULT 0,
    tglexp timestamp without time zone,
    idtrsretur character varying(150),
    kodeprod character varying(100),
    idorder character varying(150),
    dateupd timestamp without time zone,
    sakantor character varying(50),
    detinfo text,
    pothutang numeric(50,3),
    notrsretur character varying(100),
    jmlkonversi numeric(50,3) DEFAULT 0,
    jmlprosesrakit numeric(20,3) DEFAULT 0,
    jmltagihki numeric(20,3) DEFAULT 0,
    potongan2 numeric(35,20) DEFAULT 0,
    potongan3 numeric(35,20) DEFAULT 0,
    potongan4 numeric(35,20) DEFAULT 0,
    hppdasar numeric(35,20) DEFAULT 0,
    jenis_pajak character varying(10)
);


ALTER TABLE tbl_imdt OWNER TO sysi5adm;

--
-- Name: tbl_imhd; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_imhd (
    notransaksi character varying(50) NOT NULL,
    kodekantor character varying(50),
    kantortujuan character varying(50),
    tanggal timestamp without time zone,
    tipe character varying(20),
    notrsorder character varying(50),
    kodesupel character varying(50),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    keterangan text,
    totalitem numeric(20,3) DEFAULT 0,
    totalitempesan numeric(20,3) DEFAULT 0,
    subtotal numeric(20,3) DEFAULT 0,
    potfaktur numeric(25,10) DEFAULT 0,
    pajak numeric(20,3) DEFAULT 0,
    biayalain numeric(20,3) DEFAULT 0,
    prpajak numeric(10,3) DEFAULT 0,
    dppesanan numeric(20,3) DEFAULT 0,
    jmldeposit numeric(20,3) DEFAULT 0,
    totalakhir numeric(20,3) DEFAULT 0,
    carabayar character varying(20),
    jmltunai numeric(20,3) DEFAULT 0,
    jmlkredit numeric(20,3) DEFAULT 0,
    potnomfaktur numeric(20,3) DEFAULT 0,
    byr_krd_jt timestamp without time zone,
    byr_krd_no character varying(30),
    krd_jml_pot numeric(20,3) DEFAULT 0,
    krd_jml_byr numeric(20,3) DEFAULT 0,
    ppn character varying(30),
    notrsretur character varying(100),
    acc_potongan character varying(30),
    acc_pajak character varying(30),
    acc_biayalain character varying(30),
    acc_tunai character varying(30),
    acc_kredit character varying(30),
    acc_hpp character varying(30),
    acc_deposit character varying(30),
    acc_dppesanan character varying(30),
    acc_biaya_pot character varying(30),
    acc_beda_cab character varying(30),
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp without time zone,
    biaya_msk_total boolean,
    compname character varying(255),
    shiftkerja character varying(20),
    tanggal_sa date,
    bc_trf_sts boolean DEFAULT false,
    tottagihki numeric(20,3) DEFAULT 0,
    totitemretur numeric(20,3) DEFAULT 0,
    swt_sa_sts boolean DEFAULT false,
    prpotfaktur numeric(25,10),
    nofp character varying(100),
    status_online boolean DEFAULT false,
    compname_online character varying(255),
    user_online character varying(50),
    mode_retur character varying(5),
    jenis_pajak character varying(10),
    biaya_msk_total2 character varying(10),
    userizin character varying(50)
);


ALTER TABLE tbl_imhd OWNER TO sysi5adm;

--
-- Name: COLUMN tbl_imhd.acc_potongan; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_imhd.acc_potongan IS 'POTONGAN';


--
-- Name: COLUMN tbl_imhd.acc_pajak; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_imhd.acc_pajak IS 'PAJAK';


--
-- Name: COLUMN tbl_imhd.acc_biayalain; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_imhd.acc_biayalain IS 'BIAYA';


--
-- Name: tbl_imrakitan; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_imrakitan (
    iddetail character varying(150) NOT NULL,
    iddetailtrs character varying(150),
    notransaksi character varying(50),
    tipe character varying(20),
    kodeitem character varying(100),
    kodeitemrakitan character varying(100),
    jumlah numeric(20,3) DEFAULT 0,
    satuan character varying(50),
    harga numeric(20,3) DEFAULT 0,
    total numeric(20,3) DEFAULT 0,
    jumlahtrs numeric(20,3) DEFAULT 0,
    satuantrs character varying(50),
    dateupd timestamp without time zone,
    jmlkonversi numeric(50,3) DEFAULT 0
);


ALTER TABLE tbl_imrakitan OWNER TO sysi5adm;

SET default_with_oids = true;

--
-- Name: tbl_infodb; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_infodb (
    versidb character varying(255),
    versiupdate character varying(20)
);


ALTER TABLE tbl_infodb OWNER TO sysi5adm;

SET default_with_oids = false;

--
-- Name: tbl_item; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_item (
    kodeitem character varying(100) NOT NULL,
    namaitem text,
    jenis character varying(50),
    tipe character varying(15) DEFAULT 'Y'::character varying,
    matauang character varying(50),
    serial character varying(15) DEFAULT 'N'::character varying,
    konsinyasi character varying(15) DEFAULT 'N'::character varying,
    stokmin numeric(20,3) DEFAULT 0,
    sistemhargajual character varying(1) DEFAULT 'J'::character varying,
    opsihargajual boolean DEFAULT true,
    rak character varying(100),
    satuan character varying(50),
    hargapokok numeric(35,20) DEFAULT 0,
    prhargajual1 numeric(20,3) DEFAULT 0,
    hargajual1 numeric(20,3) DEFAULT 0,
    keterangan text,
    supplier1 character varying(50),
    supplier2 character varying(50),
    supplier3 character varying(50),
    gambar bytea,
    statusjual character varying(15),
    merek character varying(50),
    hppsys character varying(10),
    sistempajak numeric DEFAULT 0,
    opsiflexhargajual boolean DEFAULT false,
    hargarakit numeric(20,3) DEFAULT 0,
    statushapus character varying(15),
    stok numeric(20,3) DEFAULT 0,
    dept character varying(50),
    pendingin character varying(15) DEFAULT 'N'::character varying,
    acc_hpp character varying(30),
    acc_pendapatan character varying(30),
    acc_persediaan character varying(30),
    acc_jasa character varying(30),
    acc_noninventory character varying(30),
    acc_perbahanbaku character varying(30),
    acc_bytenagakerja character varying(30),
    acc_byoverhead character varying(30),
    dateupd timestamp without time zone,
    tmphp numeric(20,3) DEFAULT 0,
    tmpjml numeric(20,3) DEFAULT 0,
    tmpnilai numeric(20,3) DEFAULT 0,
    gambarfiles text,
    tanggal_add timestamp without time zone,
    opsihargarakitan boolean DEFAULT false,
    nonpajakex boolean DEFAULT false,
    opsidefhargapokok boolean DEFAULT false,
    jenis_pajak character varying(10),
    brgjasa_refcode character varying(10),
    opt character varying(10)
);


ALTER TABLE tbl_item OWNER TO sysi5adm;

--
-- Name: tbl_item_ik; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_item_ik (
    iddetail character varying(150) NOT NULL,
    iddetailim character varying(150) NOT NULL,
    iddetailtrs character varying(150),
    notransaksi character varying(100),
    kodekantor character varying(50),
    tanggal timestamp without time zone,
    tipe character varying(20),
    kodeitem character varying(100),
    jumlahdasar numeric(20,3) DEFAULT 0,
    satuandasar character varying(50),
    hargadasar numeric(35,20) DEFAULT 0,
    jmlretur numeric(20,3) DEFAULT 0,
    jmlkotagih numeric(20,3) DEFAULT 0,
    iddetailserial character varying(150),
    origin_tipe character varying(20),
    origin_iddt character varying(150),
    ori_iddetail character varying(150),
    ori_tipe character varying(20),
    noserial character varying(255),
    CONSTRAINT tbl_item_ik_chk_notrsnull CHECK ((((notransaksi)::text <> NULL::text) OR ((notransaksi)::text <> ''::text)))
);


ALTER TABLE tbl_item_ik OWNER TO sysi5adm;

--
-- Name: tbl_item_ikko; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_item_ikko (
    iddetail character varying(150) NOT NULL,
    iddetailik character varying(150),
    iddetailtrs character varying(150),
    notransaksi character varying(100),
    kodeitem character varying(100),
    jumlahdasar numeric(35,20) DEFAULT 0,
    hargadasar numeric(35,20) DEFAULT 0,
    iddetailserial character varying(150)
);


ALTER TABLE tbl_item_ikko OWNER TO sysi5adm;

--
-- Name: tbl_item_ikret; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_item_ikret (
    iddetail character varying(150) NOT NULL,
    iddetailik character varying(150),
    iddetailtrs character varying(150),
    notransaksi character varying(100),
    kodeitem character varying(100),
    jumlahdasar numeric(20,3) DEFAULT 0,
    hargadasar numeric(35,20) DEFAULT 0,
    origin_tipe character varying(20),
    origin_iddt character varying(150),
    ori_iddetail character varying(150),
    ori_tipe character varying(20)
);


ALTER TABLE tbl_item_ikret OWNER TO sysi5adm;

--
-- Name: tbl_item_im; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_item_im (
    iddetail character varying(150) NOT NULL,
    iddetailtrs character varying(150),
    notransaksi character varying(100),
    kodekantor character varying(50),
    tanggal timestamp without time zone,
    tgl_trs timestamp without time zone,
    tipe character varying(20),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    kodeitem character varying(100),
    jumlahdasar numeric(20,3) DEFAULT 0,
    satuandasar character varying(50),
    hargadasar numeric(35,20) DEFAULT 0,
    masuk numeric(20,3) DEFAULT 0,
    keluar numeric(20,3) DEFAULT 0,
    remasuk numeric(20,3) DEFAULT 0,
    rekeluar numeric(20,3) DEFAULT 0,
    transfer numeric(20,3) DEFAULT 0,
    sisa numeric(20,3) DEFAULT 0,
    keluar_konsi numeric(20,3) DEFAULT 0,
    rekeluar_konsi numeric(20,3) DEFAULT 0,
    remasuk_konsi numeric(20,3) DEFAULT 0,
    sisa_konsi numeric(20,3) DEFAULT 0,
    flagavg smallint DEFAULT (0)::smallint,
    origin_iddt character varying(150),
    origin_tipe character varying(20),
    ori_iddetail character varying(150),
    ori_tipe character varying(20),
    ori_id_trf character varying(150),
    CONSTRAINT tbl_item_im_chk_notrs_null CHECK ((((notransaksi)::text <> NULL::text) AND ((notransaksi)::text <> ''::text)))
);


ALTER TABLE tbl_item_im OWNER TO sysi5adm;

--
-- Name: tbl_item_imret; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_item_imret (
    iddetail character varying(150) NOT NULL,
    iddetailim character varying(150),
    iddetailtrs character varying(150),
    notransaksi character varying(100),
    kodeitem character varying(100),
    jumlahdasar numeric(20,3) DEFAULT 0,
    hargadasar numeric(35,20) DEFAULT 0,
    idtrsserial character varying(150),
    ori_iddetail character varying(150),
    ori_tipe character varying(20)
);


ALTER TABLE tbl_item_imret OWNER TO sysi5adm;

--
-- Name: tbl_item_rekap; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_item_rekap (
    kodeitem character varying(100),
    kodekantor character varying(50),
    bulan integer,
    tahun integer,
    satuan character varying(50),
    awal numeric(20,3) DEFAULT 0,
    awal_nilai numeric(20,3) DEFAULT 0,
    awal_total numeric(20,3) DEFAULT 0,
    masuk numeric(20,3) DEFAULT 0,
    masuk_nilai numeric(20,3) DEFAULT 0,
    masuk_total numeric(20,3) DEFAULT 0,
    keluar numeric(20,3) DEFAULT 0,
    keluar_nilai numeric(20,3) DEFAULT 0,
    keluar_total numeric(20,3) DEFAULT 0,
    akhir numeric(20,3) DEFAULT 0,
    akhir_nilai numeric(20,3) DEFAULT 0,
    akhir_total numeric(20,3) DEFAULT 0
);


ALTER TABLE tbl_item_rekap OWNER TO sysi5adm;

--
-- Name: tbl_item_sa; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_item_sa (
    iddetailtrs character varying(150) NOT NULL,
    notransaksi character varying(100),
    tipe character varying(20),
    kodeitem character varying(100),
    tanggal timestamp without time zone,
    tgl_trs timestamp without time zone,
    nobaris integer DEFAULT 0,
    kodekantor character varying(50),
    jumlah numeric(20,3) DEFAULT 0,
    satuan character varying(50),
    harga numeric(35,20) DEFAULT 0,
    total numeric(20,3) DEFAULT 0,
    jmlkonversi numeric(20,3) DEFAULT 0,
    hppdasar numeric(35,20) DEFAULT 0,
    jmlretur numeric(35,20) DEFAULT 0
);


ALTER TABLE tbl_item_sa OWNER TO sysi5adm;

--
-- Name: tbl_itemdisp; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemdisp (
    iddiskon character varying(50) NOT NULL,
    kodeitemd character varying(100),
    kodeitems character varying(100),
    jenis character varying(50),
    merek character varying(50),
    tgldari timestamp(6) without time zone,
    tglsampai timestamp(6) without time zone,
    pot1 numeric(20,3) DEFAULT 0,
    pot2 numeric(20,3) DEFAULT 0,
    pot3 numeric(20,3) DEFAULT 0,
    pot4 numeric(20,3) DEFAULT 0,
    stsact boolean DEFAULT false,
    tipeper character varying(10),
    jamdari timestamp without time zone,
    jamsampai timestamp without time zone,
    w1 boolean DEFAULT false,
    w2 boolean DEFAULT false,
    w3 boolean DEFAULT false,
    w4 boolean DEFAULT false,
    w5 boolean DEFAULT false,
    w6 boolean DEFAULT false,
    w7 boolean DEFAULT false,
    prioritas numeric(10,0) DEFAULT 0,
    stsvcr boolean DEFAULT false
);


ALTER TABLE tbl_itemdisp OWNER TO sysi5adm;

--
-- Name: tbl_itemdispdt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemdispdt (
    kodeitem character varying(100),
    satuan character varying(50),
    opsidiskon integer,
    diskon1 numeric(20,3),
    diskon2 numeric(20,3),
    diskon3 numeric(20,3),
    diskon4 numeric(20,3),
    disknom1 numeric(40,20),
    disknom2 numeric(40,20),
    disknom3 numeric(40,20),
    disknom4 numeric(40,20),
    iddiskon character varying(50),
    kgruppel character varying(20)
);


ALTER TABLE tbl_itemdispdt OWNER TO sysi5adm;

--
-- Name: tbl_itemhj; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemhj (
    iddetail character varying(150) NOT NULL,
    kodeitem character varying(100),
    tipehj character varying(10),
    jmlsampai numeric(20,3) DEFAULT 0,
    level integer DEFAULT 0,
    prosentase numeric(20,3) DEFAULT 0,
    satuan character varying(50),
    hargajual numeric(35,20) DEFAULT 0,
    dateupd timestamp without time zone
);


ALTER TABLE tbl_itemhj OWNER TO sysi5adm;

--
-- Name: tbl_itemjenis; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemjenis (
    jenis character varying(50) NOT NULL,
    ketjenis character varying(100)
);


ALTER TABLE tbl_itemjenis OWNER TO sysi5adm;

--
-- Name: tbl_itemketerangan; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemketerangan (
    kodeket character varying(50) NOT NULL,
    keterangan character varying(300),
    jenisket character varying(50) NOT NULL
);


ALTER TABLE tbl_itemketerangan OWNER TO sysi5adm;

--
-- Name: tbl_itemmerek; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemmerek (
    merek character varying(50) NOT NULL,
    ketmerek character varying(100)
);


ALTER TABLE tbl_itemmerek OWNER TO sysi5adm;

--
-- Name: tbl_itemopname; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemopname (
    iddetail character varying(150) NOT NULL,
    periode character varying(20),
    tanggal timestamp without time zone,
    kodeitem character varying(100) NOT NULL,
    kodekantor character varying(50),
    satuan character varying(50),
    jmlsebelum numeric(20,3) DEFAULT 0,
    jmlfisik numeric(20,3) DEFAULT 0,
    jmlselisih numeric(20,3) DEFAULT 0,
    kodeacc character varying(30),
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp without time zone,
    harga numeric(35,20) DEFAULT 0,
    total numeric(20,3) DEFAULT 0,
    compname character varying(255),
    jmlkonversi numeric(20,3) DEFAULT 0,
    hppdasar numeric(35,20) DEFAULT 0,
    bc_trf_sts boolean DEFAULT false,
    keterangan text,
    userizin character varying(50)
);


ALTER TABLE tbl_itemopname OWNER TO sysi5adm;

--
-- Name: tbl_itempotongan; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itempotongan (
    iddetail character varying(150) NOT NULL,
    kodeitem character varying(100),
    kodegrup character varying(50),
    jumlah numeric(20,3) DEFAULT 0,
    pot1 numeric(20,3) DEFAULT 0,
    pot2 numeric(20,3) DEFAULT 0,
    pot3 numeric(20,3) DEFAULT 0,
    pot4 numeric(20,3) DEFAULT 0,
    dateupd timestamp without time zone
);


ALTER TABLE tbl_itempotongan OWNER TO sysi5adm;

--
-- Name: tbl_itempromo; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itempromo (
    idpromo character varying(50) NOT NULL,
    kodeitemd character varying(100),
    kodeitems character varying(100),
    jenis character varying(50),
    merek character varying(50),
    tgldari timestamp without time zone,
    tglsampai timestamp without time zone,
    stsact boolean DEFAULT false,
    tipeper character varying(10),
    jamdari timestamp without time zone,
    jamsampai timestamp without time zone,
    w1 boolean DEFAULT false,
    w2 boolean DEFAULT false,
    w3 boolean DEFAULT false,
    w4 boolean DEFAULT false,
    w5 boolean DEFAULT false,
    w6 boolean DEFAULT false,
    w7 boolean DEFAULT false,
    prioritas numeric(10,0) DEFAULT 0
);


ALTER TABLE tbl_itempromo OWNER TO sysi5adm;

--
-- Name: tbl_itempromodt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itempromodt (
    kodeitem character varying(100),
    jumlahjual numeric(20,3),
    satuanjual character varying(50),
    jumlahgratis numeric(20,3),
    satuangratis character varying(50),
    idpromo character varying(50),
    kodeitemgr character varying(100),
    kelipatan boolean DEFAULT true,
    tebus boolean DEFAULT false,
    harga numeric(20,3) DEFAULT 0,
    opsigratis character varying(50) DEFAULT '1'::character varying
);


ALTER TABLE tbl_itempromodt OWNER TO sysi5adm;

--
-- Name: tbl_itemrakitan; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemrakitan (
    iddetail character varying(100) NOT NULL,
    kodeitem character varying(100),
    kodeitemrakitan character varying(100),
    jumlah numeric(20,3) DEFAULT 0,
    satuan character varying(50),
    harga numeric(20,3) DEFAULT 0,
    total numeric(20,3) DEFAULT 0,
    dateupd timestamp without time zone,
    jenis character varying(20)
);


ALTER TABLE tbl_itemrakitan OWNER TO sysi5adm;

--
-- Name: tbl_itemsatuan; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemsatuan (
    satuan character varying(50) NOT NULL,
    ketsatuan character varying(100),
    konversi numeric(20,3) DEFAULT 0,
    satuankonversi character varying(50),
    utama boolean DEFAULT false,
    unit_refcode character varying(10)
);


ALTER TABLE tbl_itemsatuan OWNER TO sysi5adm;

--
-- Name: tbl_itemsatuanjml; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemsatuanjml (
    iddetail character varying(150) NOT NULL,
    kodeitem character varying(100),
    satuan character varying(30),
    jumlahkonv numeric(20,3) DEFAULT 0,
    kodebarcode character varying(100),
    hargapokok numeric(35,20) DEFAULT 0,
    tipe character varying(20),
    dateupd timestamp without time zone,
    poin numeric(10,0),
    komisisales numeric(20,3)
);


ALTER TABLE tbl_itemsatuanjml OWNER TO sysi5adm;

--
-- Name: tbl_itemserial; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemserial (
    noserial character varying(255) NOT NULL,
    kodeitem character varying(100),
    dateupd timestamp without time zone,
    kodekantor character varying(50),
    tipe character varying(20),
    notransaksi character varying(50),
    iddetail character varying(150),
    harga numeric(35,20) DEFAULT 0,
    origin_tipe character varying(20),
    origin_iddt character varying(150)
);


ALTER TABLE tbl_itemserial OWNER TO sysi5adm;

--
-- Name: tbl_itemserial_kotag; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemserial_kotag (
    noserial character varying(255) NOT NULL,
    kodeitem character varying(100),
    dateupd timestamp(6) without time zone,
    kodekantor character varying(50),
    tipe character varying(20),
    notransaksi character varying(50),
    iddetail character varying(150),
    harga numeric(20,3) DEFAULT 0,
    iddetailtrs character varying(150),
    notrskonsinyasi character varying(50)
);


ALTER TABLE tbl_itemserial_kotag OWNER TO sysi5adm;

--
-- Name: tbl_itemserialdt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemserialdt (
    noserial character varying(255),
    tipe character varying(20),
    notransaksi character varying(50),
    iddetail character varying(150),
    kodeitem character varying(100),
    kodekantor character varying(50),
    dateupd timestamp without time zone,
    harga numeric(35,20) DEFAULT 0,
    serialtipe character varying(20),
    serialiddetail character varying(150),
    iddetailrakitan character varying(150),
    idtrsretur character varying(150),
    statuskotag character varying(15) DEFAULT 'N'::character varying,
    origin_tipe character varying(20),
    origin_iddt character varying(150)
);


ALTER TABLE tbl_itemserialdt OWNER TO sysi5adm;

--
-- Name: tbl_itemserialmanage; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemserialmanage (
    iddetail character varying(150) NOT NULL,
    periode character varying(20),
    tanggal timestamp(6) without time zone,
    kodeitem character varying(100) NOT NULL,
    kodekantor character varying(50),
    satuan character varying(50),
    jmlsebelum numeric(20,3) DEFAULT 0,
    jmlfisik numeric(20,3) DEFAULT 0,
    jmlselisih numeric(20,3) DEFAULT 0,
    kodeacc character varying(30),
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp(6) without time zone,
    harga numeric(20,3) DEFAULT 0,
    total numeric(20,3) DEFAULT 0,
    compname character varying(255),
    jmlserial numeric(20,3) DEFAULT 0
);


ALTER TABLE tbl_itemserialmanage OWNER TO sysi5adm;

SET default_with_oids = true;

--
-- Name: tbl_itemstok; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itemstok (
    kodeitem character varying(100),
    kantor character varying(50),
    stok numeric(20,3),
    hppdasar numeric(35,20) DEFAULT 0
);


ALTER TABLE tbl_itemstok OWNER TO sysi5adm;

SET default_with_oids = false;

--
-- Name: tbl_itktdt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itktdt (
    iddetail character varying(150) NOT NULL,
    nobaris integer DEFAULT 0,
    notransaksi character varying(50),
    kodeitem character varying(100),
    jumlah numeric(20,3) DEFAULT 0,
    jmlpesan numeric(20,3) DEFAULT 0,
    satuan character varying(50),
    harga numeric(20,3) DEFAULT 0,
    potongan numeric(35,20) DEFAULT 0,
    potongan2 numeric(35,20) DEFAULT 0,
    potongan3 numeric(35,20) DEFAULT 0,
    potongan4 numeric(35,20) DEFAULT 0,
    total numeric(20,3) DEFAULT 0,
    pajak numeric(20,3) DEFAULT 0,
    jmlrmasuk numeric(20,3) DEFAULT 0,
    jmlkeluar numeric(20,3) DEFAULT 0,
    jmlrkeluar numeric(20,3) DEFAULT 0,
    jmlsisa numeric(20,3) DEFAULT 0,
    jmlkonsibayar numeric(20,3) DEFAULT 0,
    idorder character varying(150),
    dateupd timestamp(6) without time zone,
    idtrsretur character varying(150),
    jmlretur numeric(20,3) DEFAULT 0,
    detinfo text,
    notrsretur character varying(100),
    potpiutang numeric(50,3),
    jmlkonversi numeric(50,3) DEFAULT 0,
    jmlterimajadi numeric(20,3) DEFAULT 0,
    jenis character varying(20),
    sistemhargajual character varying(1),
    hppdasar numeric(35,20) DEFAULT 0,
    tglexp timestamp(6) without time zone,
    kodeprod character varying(100),
    jenis_pajak character varying(10),
    taxppnbm numeric(20,3)
);


ALTER TABLE tbl_itktdt OWNER TO sysi5adm;

--
-- Name: tbl_itkthd; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itkthd (
    notransaksi character varying(50) NOT NULL,
    kodekantor character varying(50),
    kantordari character varying(50),
    tanggal timestamp(6) without time zone,
    tipe character varying(20),
    notrsorder character varying(50),
    kodesupel character varying(50),
    kodesales character varying(50),
    kodesales2 character varying(50),
    kodesales3 character varying(50),
    kodesales4 character varying(50),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    keterangan text,
    totalitemin numeric(20,3) DEFAULT 0,
    totalitemout numeric(20,3) DEFAULT 0,
    totalitempesan numeric(20,3) DEFAULT 0,
    subtotal numeric(20,3) DEFAULT 0,
    subtoin numeric(20,3) DEFAULT 0,
    subtotout numeric(20,3) DEFAULT 0,
    potfaktur numeric(25,10) DEFAULT 0,
    pajakin numeric(20,3) DEFAULT 0,
    prpajakin numeric(10,3) DEFAULT 0,
    pajakout numeric(20,3) DEFAULT 0,
    prpajakout numeric(10,3) DEFAULT 0,
    biayalain numeric(20,3) DEFAULT 0,
    totalakhir numeric(20,3) DEFAULT 0,
    carabayar character varying(20),
    jmltunai numeric(20,3) DEFAULT 0,
    jmlkredit numeric(20,3) DEFAULT 0,
    jmldebit numeric(20,3) DEFAULT 0,
    jmlkk numeric(20,3) DEFAULT 0,
    dppesanan numeric(20,3) DEFAULT 0,
    komisi1 numeric(20,3) DEFAULT 0,
    komisi2 numeric(20,3) DEFAULT 0,
    komisi3 numeric(20,3) DEFAULT 0,
    komisi4 numeric(20,3) DEFAULT 0,
    nofp character varying(100),
    acc_potongan character varying(30),
    acc_pajak_in character varying(30),
    acc_pajak character varying(30),
    acc_biayalain character varying(30),
    acc_tunai character varying(30),
    acc_kredit character varying(30),
    acc_sales character varying(30),
    acc_hpp character varying(30),
    acc_debit character varying(30),
    acc_kk character varying(30),
    acc_deposit character varying(30),
    acc_dppesanan character varying(30),
    acc_biaya_pot character varying(30),
    byr_krd_jt timestamp(6) without time zone,
    byr_krd_no character varying(30),
    byr_debit_bank character varying(30),
    byr_kk_bank character varying(30),
    byr_debit_no character varying(100),
    byr_kk_no character varying(100),
    krd_jml_pot numeric(20,3) DEFAULT 0,
    krd_jml_byr numeric(20,3) DEFAULT 0,
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp(6) without time zone,
    tanggal_sa date,
    biaya_msk_total boolean,
    potnomfaktur numeric(20,3) DEFAULT 0,
    compname character varying(255),
    shiftkerja character varying(20),
    point_ik numeric(20,3) DEFAULT 0,
    point_sts integer DEFAULT 0,
    notrsretur character varying(100),
    point_notrans character varying(50),
    jmldeposit numeric(20,3) DEFAULT 0,
    ppn character varying(30),
    byr_komisi1 boolean,
    byr_komisi2 boolean,
    byr_komisi3 boolean,
    byr_komisi4 boolean,
    bc_trf_sts boolean DEFAULT false,
    status_online boolean DEFAULT false,
    compname_online character varying(255),
    user_online character varying(50),
    jmlemoney numeric(20,3) DEFAULT 0,
    byr_emoney_no character varying(100),
    byr_emoney_prod character varying(30),
    acc_emoney character varying(30),
    acc_sales_hut character varying(30) DEFAULT ''::character varying,
    opsikembalian character varying(5),
    jmlopkembali numeric(20,3),
    acc_donasi character varying(30),
    krd_jml_pot_ls numeric(20,3) DEFAULT 0,
    krd_jml_byr_ls numeric(20,3) DEFAULT 0,
    jenis_pajak_in character varying(10),
    jenis_pajak_out character varying(10),
    biaya_msk_total2 character varying(10),
    userizin character varying(50),
    prpajakppnbm numeric(10,3),
    pajakppnbm numeric(20,3),
    prpajakpph23 numeric(10,3),
    pajakpph23 numeric(20,3),
    acc_pajakppnbm character varying(30),
    acc_pajakpph23 character varying(30)
);


ALTER TABLE tbl_itkthd OWNER TO sysi5adm;

--
-- Name: COLUMN tbl_itkthd.acc_potongan; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_itkthd.acc_potongan IS 'POTONGAN';


--
-- Name: COLUMN tbl_itkthd.acc_pajak_in; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_itkthd.acc_pajak_in IS 'PAJAK MASUKAN';


--
-- Name: COLUMN tbl_itkthd.acc_pajak; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_itkthd.acc_pajak IS 'PAJAK KELUARAN';


--
-- Name: COLUMN tbl_itkthd.acc_biayalain; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_itkthd.acc_biayalain IS 'BIAYA';


--
-- Name: COLUMN tbl_itkthd.acc_tunai; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_itkthd.acc_tunai IS 'BAYAR TUNAI';


--
-- Name: COLUMN tbl_itkthd.acc_kredit; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_itkthd.acc_kredit IS 'BAYAR KREDIT';


--
-- Name: COLUMN tbl_itkthd.acc_sales; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_itkthd.acc_sales IS 'SALES';


--
-- Name: COLUMN tbl_itkthd.acc_deposit; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_itkthd.acc_deposit IS 'BAYAR DEPOSIT';


--
-- Name: tbl_itrdt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itrdt (
    iddetail character varying(150) NOT NULL,
    nobaris integer DEFAULT 0,
    notransaksi character varying(50),
    kodeitem character varying(100),
    jumlah numeric(20,3) DEFAULT 0,
    satuan character varying(50),
    dateupd timestamp without time zone,
    detinfo text,
    jmlkonversi numeric(20,3) DEFAULT 0,
    hppdasar numeric(35,20) DEFAULT 0,
    tglexp timestamp(6) without time zone,
    kodeprod character varying(100)
);


ALTER TABLE tbl_itrdt OWNER TO sysi5adm;

--
-- Name: tbl_itrhd; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_itrhd (
    notransaksi character varying(50) NOT NULL,
    kodekantor character varying(50),
    kantordari character varying(50),
    kantortujuan character varying(50),
    tanggal timestamp without time zone,
    tipe character varying(20),
    keterangan text,
    acc_persediaan character varying(30),
    totalitem numeric(20,3) DEFAULT 0,
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp without time zone,
    shiftkerja character varying(20),
    mob_owner_id character varying(20),
    mob_trf_sts boolean,
    bc_trf_sts boolean DEFAULT false,
    status_online boolean DEFAULT false,
    compname_online character varying(255),
    user_online character varying(50),
    userizin character varying(50)
);


ALTER TABLE tbl_itrhd OWNER TO sysi5adm;

--
-- Name: COLUMN tbl_itrhd.bc_trf_sts; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_itrhd.bc_trf_sts IS 'status transfer beda cabang. digunakan oleh web app';


--
-- Name: tbl_kantor; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_kantor (
    kodekantor character varying(50) NOT NULL,
    fungsi character varying(20),
    namakantor character varying(200),
    alamat text,
    notelepon character varying(150),
    fax character varying(150),
    cabang boolean DEFAULT false,
    kodeacc character varying(30),
    mobile boolean DEFAULT false,
    stspakai boolean DEFAULT false,
    nompajak numeric(20,3) DEFAULT 0,
    stsaktif character varying(15) DEFAULT 'Y'::character varying,
    whatsapp character varying(20),
    email character varying(100),
    jenis_pajak character varying(10)
);


ALTER TABLE tbl_kantor OWNER TO sysi5adm;

--
-- Name: tbl_kasktsetting; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_kasktsetting (
    kasktsetting character varying(50) NOT NULL,
    kodekategori character varying(20)
);


ALTER TABLE tbl_kasktsetting OWNER TO sysi5adm;

--
-- Name: tbl_kaslaci; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_kaslaci (
    nama_user character varying(50) NOT NULL,
    shift character varying(10),
    kas_awal numeric(20,3) DEFAULT 0,
    kas_masuk numeric(20,3) DEFAULT 0,
    kas_akhir numeric(20,3) DEFAULT 0,
    wkt_mulai timestamp(6) without time zone,
    wkt_akhir timestamp(6) without time zone,
    login_flag boolean DEFAULT false,
    kas_keluar numeric(20,3),
    nama_komputer character varying(20),
    notransaksi character varying(50) NOT NULL
);


ALTER TABLE tbl_kaslaci OWNER TO sysi5adm;

--
-- Name: tbl_kaslacidt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_kaslacidt (
    notransaksi character varying(50) NOT NULL,
    nama_pengambil character varying(50),
    kas_keluar numeric(20,3),
    keterangan_p character varying(100),
    iddetail character varying(200) NOT NULL
);


ALTER TABLE tbl_kaslacidt OWNER TO sysi5adm;

--
-- Name: tbl_kategori_kas; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_kategori_kas (
    kodekategori character varying(20) NOT NULL,
    namakategori character varying(150),
    grupaktivitas character varying(20),
    flagdel boolean DEFAULT false
);


ALTER TABLE tbl_kategori_kas OWNER TO sysi5adm;

--
-- Name: tbl_logaktivitas_akuntansi; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_logaktivitas_akuntansi (
    object character varying(100) NOT NULL,
    value character varying(100),
    description character varying(100) NOT NULL,
    iddetail character varying(150),
    notransaksi character varying(100),
    kodeacc character varying(50),
    cmd character varying(20) NOT NULL,
    user1 character varying(50) NOT NULL,
    shift character varying(20),
    compname character varying(200) NOT NULL,
    kodekantor character varying(20) NOT NULL,
    dateupd timestamp without time zone NOT NULL,
    id character varying(100) NOT NULL,
    nama_app character varying(20),
    versi_app character varying(100),
    userizin character varying(50)
);


ALTER TABLE tbl_logaktivitas_akuntansi OWNER TO sysi5adm;

--
-- Name: tbl_logaktivitas_impor; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_logaktivitas_impor (
    object character varying(100) NOT NULL,
    value character varying(100),
    description character varying(100) NOT NULL,
    user1 character varying(50) NOT NULL,
    shift character varying(20),
    compname character varying(200) NOT NULL,
    kodekantor character varying(20) NOT NULL,
    dateupd timestamp(6) without time zone NOT NULL,
    id character varying(100) NOT NULL,
    nama_app character varying(20),
    versi_app character varying(100),
    userizin character varying(50)
);


ALTER TABLE tbl_logaktivitas_impor OWNER TO sysi5adm;

--
-- Name: tbl_logaktivitas_master; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_logaktivitas_master (
    object character varying(100) NOT NULL,
    value character varying(100),
    description character varying(100) NOT NULL,
    cmd character varying(20) NOT NULL,
    user1 character varying(50) NOT NULL,
    shift character varying(20),
    compname character varying(200) NOT NULL,
    kodekantor character varying(20) NOT NULL,
    dateupd timestamp(6) without time zone NOT NULL,
    id character varying(100) NOT NULL,
    nama_app character varying(20),
    versi_app character varying(100),
    userizin character varying(50)
);


ALTER TABLE tbl_logaktivitas_master OWNER TO sysi5adm;

--
-- Name: tbl_logaktivitas_sistem; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_logaktivitas_sistem (
    object character varying(100) NOT NULL,
    value character varying(100),
    description character varying(100) NOT NULL,
    iddetail character varying(150),
    notransaksi character varying(100),
    cmd character varying(20) NOT NULL,
    user1 character varying(50) NOT NULL,
    shift character varying(20),
    kodekantor character varying(20) NOT NULL,
    nama_app character varying(20),
    versi_app character varying(100),
    dateupd timestamp without time zone NOT NULL,
    compname character varying(200) NOT NULL,
    id character varying(100) NOT NULL,
    userizin character varying(50)
);


ALTER TABLE tbl_logaktivitas_sistem OWNER TO sysi5adm;

--
-- Name: tbl_logaktivitas_transaksi; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_logaktivitas_transaksi (
    object character varying(100) NOT NULL,
    value character varying(100),
    description character varying(100) NOT NULL,
    iddetail character varying(150),
    notransaksi character varying(100),
    cmd character varying(20) NOT NULL,
    user1 character varying(50) NOT NULL,
    shift character varying(20),
    kodekantor character varying(20) NOT NULL,
    dateupd timestamp without time zone NOT NULL,
    compname character varying(200) NOT NULL,
    id character varying(100) NOT NULL,
    nama_app character varying(20),
    versi_app character varying(100),
    userizin character varying(50),
    datajson json
);


ALTER TABLE tbl_logaktivitas_transaksi OWNER TO sysi5adm;

--
-- Name: tbl_matauang; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_matauang (
    matauang character varying(50) NOT NULL,
    ketmatauang character varying(100),
    rate numeric(35,20) DEFAULT 0,
    utama boolean DEFAULT false,
    acc_hutang character varying(50),
    acc_piutang character varying(50),
    acc_byrtunai character varying(50),
    acc_byrbank character varying(50),
    tipe character varying(5)
);


ALTER TABLE tbl_matauang OWNER TO sysi5adm;

SET default_with_oids = true;

--
-- Name: tbl_mu_ratesa; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_mu_ratesa (
    matauang character varying(50),
    tanggal timestamp without time zone,
    rate numeric(35,20)
);


ALTER TABLE tbl_mu_ratesa OWNER TO sysi5adm;

SET default_with_oids = false;

--
-- Name: tbl_ongkir; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_ongkir (
    id character varying(150) NOT NULL,
    expedisi character varying(50),
    kota character varying(100),
    negara character varying(100),
    biaya1 numeric(20,3) DEFAULT 0,
    biaya2 numeric(20,3) DEFAULT 0,
    biaya3 numeric(20,3) DEFAULT 0,
    keterangan text,
    kotatujuan character varying(100),
    kodekantor character varying(50),
    provinsi_asal character varying(50),
    provinsi_tujuan character varying(50),
    id_provinsi_asal character varying(50),
    id_provinsi_tujuan character varying(50),
    id_kota_asal character varying(50),
    id_kota_tujuan character varying(50)
);


ALTER TABLE tbl_ongkir OWNER TO sysi5adm;

--
-- Name: tbl_pengiriman; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_pengiriman (
    notrs character varying(50) NOT NULL,
    idalamat_kirim character varying(150),
    idongkir_kurir character varying(150),
    berat numeric(20,0),
    paket numeric(20,0),
    statuskirim character varying(50),
    tanggalkirim timestamp(6) without time zone,
    noresi character varying(150),
    kurir character varying(150),
    jasa character varying(50),
    layanan character varying(50),
    total numeric(20,0),
    opsioffline boolean,
    namajasa character varying(50)
);


ALTER TABLE tbl_pengiriman OWNER TO sysi5adm;

--
-- Name: tbl_perkiraan; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_perkiraan (
    kodeacc character varying(30) NOT NULL,
    parentacc character varying(30),
    kelompok character varying(2),
    tipe character varying(2),
    namaacc character varying(200),
    matauang character varying(50),
    dateupd timestamp without time zone,
    kasbank boolean DEFAULT false,
    defmuutm boolean DEFAULT false,
    aktivitas character varying(15) DEFAULT 'Operasional'::character varying
);


ALTER TABLE tbl_perkiraan OWNER TO sysi5adm;

--
-- Name: tbl_perksetting; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_perksetting (
    accsetting character varying(50) NOT NULL,
    kodeacc character varying(30),
    acckantor character varying(50) NOT NULL
);


ALTER TABLE tbl_perksetting OWNER TO sysi5adm;

--
-- Name: tbl_pesandt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_pesandt (
    iddetail character varying(150) NOT NULL,
    nobaris integer DEFAULT 0,
    notransaksi character varying(50),
    kodeitem character varying(100),
    jumlah numeric(20,3) DEFAULT 0,
    jmlterima numeric(20,3) DEFAULT 0,
    satuan character varying(50),
    harga numeric(35,20) DEFAULT 0,
    potongan numeric(35,20) DEFAULT 0,
    total numeric(20,3) DEFAULT 0,
    pajak numeric(20,3) DEFAULT 0,
    dateupd timestamp without time zone,
    detinfo text,
    sistemhargajual character varying(1),
    jmlkonversi numeric(20,3) DEFAULT 0,
    tglexp timestamp(6) without time zone,
    kodeprod character varying(100),
    jenis_pajak character varying(10),
    taxppnbm numeric(20,3)
);


ALTER TABLE tbl_pesandt OWNER TO sysi5adm;

--
-- Name: tbl_pesanhd; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_pesanhd (
    notransaksi character varying(50) NOT NULL,
    kodekantor character varying(50),
    kantortujuan character varying(50),
    tanggal timestamp without time zone,
    tipe character varying(20),
    tanggalkirim timestamp without time zone,
    jenis character varying(20),
    kodesupel character varying(50),
    kodesales character varying(50),
    kodesales2 character varying(50),
    kodesales3 character varying(50),
    kodesales4 character varying(50),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    keterangan text,
    komisi1 numeric(20,3) DEFAULT 0,
    komisi2 numeric(20,3) DEFAULT 0,
    komisi3 numeric(20,3) DEFAULT 0,
    komisi4 numeric(20,3),
    totalitem numeric(20,3) DEFAULT 0,
    totalterima numeric(20,3) DEFAULT 0,
    subtotal numeric(20,3) DEFAULT 0,
    potfaktur numeric(25,10) DEFAULT 0,
    pajak numeric(20,3) DEFAULT 0,
    biayalain numeric(20,3) DEFAULT 0,
    totalakhir numeric(20,3) DEFAULT 0,
    biaya_msk_total boolean,
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp without time zone,
    potnomfaktur numeric(20,3) DEFAULT 0,
    prpajak numeric(10,3) DEFAULT 0,
    dppesanan numeric(20,3) DEFAULT 0,
    dppesananbyr numeric(20,3) DEFAULT 0,
    acc_dppesanan character varying(30),
    acc_dpkas character varying(30),
    ppn character varying(30),
    bc_trf_sts boolean DEFAULT false,
    prpotfaktur numeric(25,10),
    acc_biaya_pot character varying(30),
    opsikirim character varying(5),
    status_online boolean DEFAULT false,
    compname_online character varying(255),
    user_online character varying(50),
    jenis_pajak character varying(10),
    biaya_msk_total2 character varying(10),
    userizin character varying(50),
    prpajakppnbm numeric(10,3),
    pajakppnbm numeric(20,3),
    prpajakpph23 numeric(10,3),
    pajakpph23 numeric(20,3)
);


ALTER TABLE tbl_pesanhd OWNER TO sysi5adm;

--
-- Name: tbl_pesanrakitan; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_pesanrakitan (
    iddetail character varying(150) NOT NULL,
    iddetailtrs character varying(150),
    notransaksi character varying(50),
    tipe character varying(20),
    kodeitem character varying(100),
    kodeitemrakitan character varying(100),
    jumlah numeric(20,3) DEFAULT 0,
    satuan character varying(50),
    harga numeric(20,3) DEFAULT 0,
    total numeric(20,3) DEFAULT 0,
    jumlahtrs numeric(20,3) DEFAULT 0,
    satuantrs character varying(50),
    dateupd timestamp without time zone,
    jenisrakit character varying(20),
    jmlkonversi numeric(20,3) DEFAULT 0
);


ALTER TABLE tbl_pesanrakitan OWNER TO sysi5adm;

--
-- Name: tbl_point_sa; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_point_sa (
    kodesupel character varying(50) NOT NULL,
    kodekantor character varying(50),
    notransaksi character varying(50),
    tanggal timestamp without time zone,
    tipe character varying(20),
    point_ik numeric(20,3) DEFAULT 0,
    tgl_trs timestamp(6) without time zone
);


ALTER TABLE tbl_point_sa OWNER TO sysi5adm;

--
-- Name: tbl_pointambil; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_pointambil (
    notransaksi character varying(50) NOT NULL,
    tipe character varying(50),
    tanggal timestamp(6) without time zone,
    periodetgl1 timestamp(6) without time zone,
    periodetgl2 timestamp(6) without time zone,
    jmlambil numeric(20,0) DEFAULT 0,
    kodesupel character varying(50),
    keterangan text,
    kodekantor character varying(50)
);


ALTER TABLE tbl_pointambil OWNER TO sysi5adm;

--
-- Name: tbl_rb_hutang; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_rb_hutang (
    noretur character varying(50),
    notrspot character varying(50),
    jmlpot numeric(20,3) DEFAULT 0
);


ALTER TABLE tbl_rb_hutang OWNER TO sysi5adm;

--
-- Name: tbl_ref_retur; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_ref_retur (
    iddetail character varying(150) NOT NULL,
    notransaksi character varying(50),
    iddetailim character varying(150),
    kodeitem character varying(150),
    rate numeric(35,20) DEFAULT 0,
    jumlah numeric(20,3) DEFAULT 0
);


ALTER TABLE tbl_ref_retur OWNER TO sysi5adm;

--
-- Name: tbl_request_upload_queue; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_request_upload_queue (
    idupload character varying(100) NOT NULL,
    entry_date timestamp without time zone,
    modul_type character varying(50),
    modul_key_value character varying(255),
    modul_key_oldvalue character varying(255),
    save_type character varying(50),
    flag_upload integer,
    ret_id character varying(20),
    ret_msg text
);


ALTER TABLE tbl_request_upload_queue OWNER TO sysi5adm;

--
-- Name: tbl_rj_piutang; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_rj_piutang (
    noretur character varying(50),
    notrspot character varying(50),
    jmlpot numeric(20,3) DEFAULT 0
);


ALTER TABLE tbl_rj_piutang OWNER TO sysi5adm;

--
-- Name: tbl_sandi; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_sandi (
    angka character varying(2),
    huruf character varying(10)
);


ALTER TABLE tbl_sandi OWNER TO sysi5adm;

--
-- Name: tbl_settingpel; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_settingpel (
    ptipe integer DEFAULT 1,
    pkelipatan numeric(20,3) DEFAULT 0,
    pnilaitukar numeric(20,3) DEFAULT 0,
    pmasadari timestamp(0) without time zone,
    pmasasampai timestamp(0) without time zone,
    pmtukardari timestamp(0) without time zone,
    pmtukarsampai timestamp(0) without time zone,
    ppotberlaku integer DEFAULT 0,
    mnote1 character varying(255),
    mnote2 character varying(255),
    pumumnopoin boolean DEFAULT false,
    pmdapatdari timestamp without time zone,
    pmdapatsampai timestamp without time zone,
    mnote3 character varying(255),
    ppointopot boolean DEFAULT false,
    mnote4 character varying(255)
);


ALTER TABLE tbl_settingpel OWNER TO sysi5adm;

--
-- Name: tbl_supel; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_supel (
    kode character varying(50) NOT NULL,
    tipe character varying(2) NOT NULL,
    nama character varying(150),
    alamat text,
    kota character varying(100),
    provinsi character varying(100),
    kodepos character varying(20),
    negara character varying(100),
    telepon character varying(200),
    fax character varying(200),
    kontak character varying(200),
    email character varying(200),
    matauang character varying(50),
    norek character varying(100),
    atasnama character varying(100),
    bank character varying(100),
    keterangan text,
    limitjmlhupi numeric(20,3) DEFAULT 0,
    limitharihupi integer DEFAULT 0,
    tipepot character varying(5),
    kgrup character varying(20),
    pilkomisi integer DEFAULT 1,
    piljmlkomisi integer DEFAULT 1,
    komisipr numeric(20,3) DEFAULT 0,
    komisinom numeric(20,3) DEFAULT 0,
    npwp character varying(100),
    harijt integer DEFAULT 0,
    kdwilayah character varying(50),
    kdsubwil character varying(50),
    kdsales character varying(50),
    maxjmlkredit numeric(20,3) DEFAULT 0,
    syspajak character varying(10),
    opsyspajak character varying(10),
    nompajak numeric(20,3),
    nik character varying(50),
    nama_npwp character varying(150),
    alamat_npwp text,
    tgl_lahir timestamp without time zone,
    opsikredit character varying(5) DEFAULT 'Y'::character varying,
    acc_kredit character varying(30),
    stsaktif character varying(15) DEFAULT 'Y'::character varying,
    cekbglunas boolean DEFAULT false,
    jenis_pajak character varying(10),
    opsi_doc character varying(10),
    paspor character varying(100),
    other_id character varying(100),
    email_pajak character varying(100),
    idtku character varying(100),
    buyercountry character varying(10)
);


ALTER TABLE tbl_supel OWNER TO sysi5adm;

--
-- Name: tbl_supel_subwil; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_supel_subwil (
    kode character varying(50) NOT NULL,
    subwilayah character varying(250)
);


ALTER TABLE tbl_supel_subwil OWNER TO sysi5adm;

--
-- Name: tbl_supel_wil; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_supel_wil (
    kode character varying(50) NOT NULL,
    wilayah character varying(250)
);


ALTER TABLE tbl_supel_wil OWNER TO sysi5adm;

--
-- Name: tbl_supelgrup; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_supelgrup (
    kgrup character varying(20) NOT NULL,
    grup character varying(100),
    potongan numeric(20,3) DEFAULT 0,
    levelharga integer,
    kelipatanpoin numeric(20,3) DEFAULT 0
);


ALTER TABLE tbl_supelgrup OWNER TO sysi5adm;

--
-- Name: tbl_tagihandt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_tagihandt (
    iddetail character varying(100),
    notransaksi character varying(200),
    jumlah numeric(20,3),
    idko_dt character varying(20)
);


ALTER TABLE tbl_tagihandt OWNER TO sysi5adm;

--
-- Name: tbl_tagihikdt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_tagihikdt (
    iddetail character varying(150) NOT NULL,
    nobaris integer DEFAULT 0,
    notransaksi character varying(50),
    kodeitem character varying(100),
    jumlah numeric(20,3) DEFAULT 0,
    jmlpesan numeric(20,3) DEFAULT 0,
    satuan character varying(50),
    harga numeric(20,3) DEFAULT 0,
    potongan numeric(35,20) DEFAULT 0,
    potongan2 numeric(35,20) DEFAULT 0,
    potongan3 numeric(35,20) DEFAULT 0,
    potongan4 numeric(35,20) DEFAULT 0,
    total numeric(20,3) DEFAULT 0,
    pajak numeric(20,3) DEFAULT 0,
    jmlrmasuk numeric(20,3) DEFAULT 0,
    jmlkeluar numeric(20,3) DEFAULT 0,
    jmlrkeluar numeric(20,3) DEFAULT 0,
    jmlsisa numeric(20,3) DEFAULT 0,
    jmlkonsibayar numeric(20,3) DEFAULT 0,
    idorder character varying(150),
    dateupd timestamp(6) without time zone,
    idtrskonsinyasi character varying(150),
    jmlretur numeric(20,3) DEFAULT 0,
    detinfo text,
    notrskonsinyasi character varying(100),
    jmlkonversi numeric(50,3),
    iddetailtrs character varying(150),
    xx integer,
    tglexp timestamp(6) without time zone,
    kodeprod character varying(100),
    jenis_pajak character varying(10),
    taxppnbm numeric(20,3)
);


ALTER TABLE tbl_tagihikdt OWNER TO sysi5adm;

--
-- Name: tbl_tagihikhd; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_tagihikhd (
    notransaksi character varying(50) NOT NULL,
    kodekantor character varying(50),
    kantordari character varying(50),
    tanggal timestamp(6) without time zone,
    tipe character varying(20),
    notrsorder character varying(50),
    kodesupel character varying(50),
    kodesales character varying(50),
    kodesales2 character varying(50),
    kodesales3 character varying(50),
    kodesales4 character varying(50),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    keterangan text,
    totalitem numeric(20,3) DEFAULT 0,
    totalitempesan numeric(20,3) DEFAULT 0,
    subtotal numeric(20,3) DEFAULT 0,
    potfaktur numeric(25,10) DEFAULT 0,
    pajak numeric(20,3) DEFAULT 0,
    biayalain numeric(20,3) DEFAULT 0,
    potnomfaktur numeric(20,3) DEFAULT 0,
    dppesanan numeric(20,3) DEFAULT 0,
    prpajak numeric(10,3) DEFAULT 0,
    totalakhir numeric(20,3) DEFAULT 0,
    carabayar character varying(20),
    jmltunai numeric(20,3) DEFAULT 0,
    jmlkredit numeric(20,3) DEFAULT 0,
    jmldebit numeric(20,3) DEFAULT 0,
    jmlkk numeric(20,3) DEFAULT 0,
    komisi1 numeric(20,3) DEFAULT 0,
    komisi2 numeric(20,3) DEFAULT 0,
    komisi3 numeric(20,3) DEFAULT 0,
    komisi4 numeric(20,3) DEFAULT 0,
    point_ik numeric(20,3) DEFAULT 0,
    point_sts integer DEFAULT 0,
    nofp character varying(100),
    ppn character varying(30),
    notrsretur character varying(100),
    acc_potongan character varying(30),
    acc_pajak character varying(30),
    acc_biayalain character varying(30),
    acc_tunai character varying(30),
    acc_kredit character varying(30),
    acc_sales character varying(30),
    acc_hpp character varying(30),
    acc_debit character varying(30),
    acc_kk character varying(30),
    acc_dppesanan character varying(30),
    acc_biaya_pot character varying(30),
    byr_krd_jt timestamp(6) without time zone,
    byr_krd_no character varying(30),
    byr_debit_bank character varying(30),
    byr_kk_bank character varying(30),
    byr_debit_no character varying(100),
    byr_kk_no character varying(100),
    krd_jml_pot numeric(20,3) DEFAULT 0,
    krd_jml_byr numeric(20,3) DEFAULT 0,
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp(6) without time zone,
    tanggal_sa date,
    biaya_msk_total boolean,
    compname character varying(255),
    shiftkerja character varying(20),
    byr_komisi1 boolean,
    byr_komisi2 boolean,
    byr_komisi3 boolean,
    byr_komisi4 boolean,
    point_notrans character varying(50),
    notransaksi_ko character varying(50),
    bc_trf_sts boolean DEFAULT false,
    mode_tagih character varying(5),
    jenis_pajak character varying(10),
    biaya_msk_total2 character varying(10),
    userizin character varying(50),
    prpajakppnbm numeric(10,3),
    pajakppnbm numeric(20,3),
    acc_pajakppnbm character varying(30)
);


ALTER TABLE tbl_tagihikhd OWNER TO sysi5adm;

--
-- Name: COLUMN tbl_tagihikhd.acc_potongan; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_tagihikhd.acc_potongan IS 'POTONGAN';


--
-- Name: COLUMN tbl_tagihikhd.acc_pajak; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_tagihikhd.acc_pajak IS 'PAJAK';


--
-- Name: COLUMN tbl_tagihikhd.acc_biayalain; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_tagihikhd.acc_biayalain IS 'BIAYA';


--
-- Name: COLUMN tbl_tagihikhd.acc_tunai; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_tagihikhd.acc_tunai IS 'BAYAR TUNAI';


--
-- Name: COLUMN tbl_tagihikhd.acc_kredit; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_tagihikhd.acc_kredit IS 'BAYAR KREDIT';


--
-- Name: COLUMN tbl_tagihikhd.acc_sales; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_tagihikhd.acc_sales IS 'SALES';


--
-- Name: tbl_tagihimdt; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_tagihimdt (
    iddetail character varying(150) NOT NULL,
    nobaris integer DEFAULT 0,
    notransaksi character varying(50),
    kodeitem character varying(100),
    jmlkonsi numeric(20,3) DEFAULT 0,
    jmlkonsiretur numeric(20,3) DEFAULT 0,
    satuan character varying(50),
    harga numeric(20,3) DEFAULT 0,
    potongan numeric(35,20) DEFAULT 0,
    total numeric(20,3) DEFAULT 0,
    pajak numeric(20,3) DEFAULT 0,
    jmllaku numeric(20,3) DEFAULT 0,
    jmlreturjual numeric(20,3) DEFAULT 0,
    jmlsisa numeric(20,3) DEFAULT 0,
    jmlkonsibayar numeric(20,3) DEFAULT 0,
    tglexp timestamp(6) without time zone,
    idtrsretur character varying(150),
    kodeprod character varying(100),
    idorder character varying(150),
    dateupd timestamp(6) without time zone,
    sakantor character varying(50),
    detinfo text,
    pothutang numeric(20,3),
    notrsretur character varying(100),
    jmlkonversi numeric(20,3),
    nom_pajak numeric(20,3),
    jmlkeluar numeric(20,3),
    jenis_pajak character varying(10)
);


ALTER TABLE tbl_tagihimdt OWNER TO sysi5adm;

--
-- Name: tbl_tagihimhd; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_tagihimhd (
    notransaksi character varying(50) NOT NULL,
    kodekantor character varying(50),
    kantortujuan character varying(50),
    tanggal timestamp(6) without time zone,
    tipe character varying(20),
    notrsorder character varying(50),
    kodesupel character varying(50),
    matauang character varying(50),
    rate numeric(35,20) DEFAULT 0,
    keterangan text,
    totalitem numeric(20,3) DEFAULT 0,
    totalitempesan numeric(20,3) DEFAULT 0,
    subtotal numeric(20,3) DEFAULT 0,
    potfaktur numeric(25,10) DEFAULT 0,
    pajak numeric(20,3) DEFAULT 0,
    biayalain numeric(20,3) DEFAULT 0,
    totalakhir numeric(20,3) DEFAULT 0,
    carabayar character varying(20),
    jmltunai numeric(20,3) DEFAULT 0,
    jmlkredit numeric(20,3) DEFAULT 0,
    acc_potongan character varying(30),
    acc_pajak character varying(30),
    acc_biayalain character varying(30),
    acc_tunai character varying(30),
    acc_kredit character varying(30),
    acc_hpp character varying(30),
    acc_tagihan character varying(30),
    acc_dppesanan character varying(30),
    acc_biaya_pot character varying(30),
    byr_krd_jt timestamp(6) without time zone,
    byr_krd_no character varying(30),
    krd_jml_pot numeric(20,3) DEFAULT 0,
    krd_jml_byr numeric(20,3) DEFAULT 0,
    user1 character varying(50),
    user2 character varying(50),
    dateupd timestamp(6) without time zone,
    tanggal_sa date,
    biaya_msk_total boolean,
    potnomfaktur numeric(20,3) DEFAULT 0,
    compname character varying(255),
    shiftkerja character varying(20),
    prpajak numeric(10,3) DEFAULT 0,
    dppesanan numeric(20,3) DEFAULT 0,
    notrsretur character varying(100),
    ppn character varying(30),
    totallaku numeric(20,3),
    totalretur numeric(20,3),
    totalkonsinyasi numeric(20,3),
    bc_trf_sts boolean DEFAULT false,
    jenis_pajak character varying(10),
    biaya_msk_total2 character varying(10),
    userizin character varying(50)
);


ALTER TABLE tbl_tagihimhd OWNER TO sysi5adm;

--
-- Name: COLUMN tbl_tagihimhd.acc_potongan; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_tagihimhd.acc_potongan IS 'POTONGAN';


--
-- Name: COLUMN tbl_tagihimhd.acc_pajak; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_tagihimhd.acc_pajak IS 'PAJAK';


--
-- Name: COLUMN tbl_tagihimhd.acc_biayalain; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_tagihimhd.acc_biayalain IS 'BIAYA';


--
-- Name: tbl_tmp; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_tmp (
    cntprsjurnal bigint,
    cntlevelrep integer DEFAULT 0,
    cntsortrep integer DEFAULT 0,
    cnt_im bigint DEFAULT 0
);


ALTER TABLE tbl_tmp OWNER TO sysi5adm;

SET default_with_oids = true;

--
-- Name: tbl_user; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_user (
    userid character varying(20) NOT NULL,
    nama character varying(150),
    password character varying(255),
    tipe character varying(5),
    loginkantor character varying(50),
    kelompok character varying(35),
    loginshift boolean,
    synchronized boolean,
    kodesales character varying(50),
    stslogin boolean DEFAULT false
);


ALTER TABLE tbl_user OWNER TO sysi5adm;

--
-- Name: COLUMN tbl_user.synchronized; Type: COMMENT; Schema: public; Owner: sysi5adm
--

COMMENT ON COLUMN tbl_user.synchronized IS 'apakah mobile user sudah dipakai atau belum';


SET default_with_oids = false;

--
-- Name: tbl_userakses; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_userakses (
    klpakses character varying(35),
    modulid character varying(50),
    mopen boolean DEFAULT false,
    mnew boolean DEFAULT false,
    medit boolean DEFAULT false,
    mdel boolean DEFAULT false,
    mlock boolean DEFAULT false,
    urut integer DEFAULT 0,
    kelompok integer,
    mlocktgl boolean DEFAULT false
);


ALTER TABLE tbl_userakses OWNER TO sysi5adm;

--
-- Name: tbl_usercus_acc; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_usercus_acc (
    klpakses character varying(35),
    modulid character varying(50),
    customacc character varying(50),
    customval character varying(50)
);


ALTER TABLE tbl_usercus_acc OWNER TO sysi5adm;

SET default_with_oids = true;

--
-- Name: tbl_userg; Type: TABLE; Schema: public; Owner: sysi5adm
--

CREATE TABLE tbl_userg (
    kelompok character varying(30) NOT NULL,
    urut integer
);


ALTER TABLE tbl_userg OWNER TO sysi5adm;

--
-- Name: iddetail; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_acckasdt
    ADD CONSTRAINT iddetail UNIQUE (iddetail);


--
-- Name: kodebarcode; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemsatuanjml
    ADD CONSTRAINT kodebarcode UNIQUE (kodebarcode);


--
-- Name: kodeitem; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT kodeitem UNIQUE (kodeitem);


--
-- Name: tbl_accdepositdt_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accdepositdt
    ADD CONSTRAINT tbl_accdepositdt_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_accdeposithd_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accdeposithd
    ADD CONSTRAINT tbl_accdeposithd_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_accjurnal_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accjurnal
    ADD CONSTRAINT tbl_accjurnal_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_acckasdt_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_acckasdt
    ADD CONSTRAINT tbl_acckasdt_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_acckashd_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_acckashd
    ADD CONSTRAINT tbl_acckashd_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_alamatkirim_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_alamatkirim
    ADD CONSTRAINT tbl_alamatkirim_pkey PRIMARY KEY (id);


--
-- Name: tbl_bank_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_bank
    ADD CONSTRAINT tbl_bank_pkey PRIMARY KEY (kodebank);


--
-- Name: tbl_byrhutangdt_copy_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangkonsidt
    ADD CONSTRAINT tbl_byrhutangdt_copy_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_byrhutangdt_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangdt
    ADD CONSTRAINT tbl_byrhutangdt_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_byrhutanghd_copy_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangkonsihd
    ADD CONSTRAINT tbl_byrhutanghd_copy_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_byrhutanghd_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutanghd
    ADD CONSTRAINT tbl_byrhutanghd_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_byrkomisislsdt_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrkomisislsdt
    ADD CONSTRAINT tbl_byrkomisislsdt_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_byrkomisislshd_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrkomisislshd
    ADD CONSTRAINT tbl_byrkomisislshd_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_byrpiutangdt_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutangdt
    ADD CONSTRAINT tbl_byrpiutangdt_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_byrpiutanghd_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutanghd
    ADD CONSTRAINT tbl_byrpiutanghd_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_byrpiutangkonsidt_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutangkonsidt
    ADD CONSTRAINT tbl_byrpiutangkonsidt_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_byrpiutangkonsihd_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutangkonsihd
    ADD CONSTRAINT tbl_byrpiutangkonsihd_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_conf_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_conf
    ADD CONSTRAINT tbl_conf_pkey PRIMARY KEY (confname);


--
-- Name: tbl_emoney_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_emoney
    ADD CONSTRAINT tbl_emoney_pkey PRIMARY KEY (kodeprod);


--
-- Name: tbl_formatnosp_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_formatnosp
    ADD CONSTRAINT tbl_formatnosp_pkey PRIMARY KEY (trid);


--
-- Name: tbl_formatnotr_pk; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_formatnotr
    ADD CONSTRAINT tbl_formatnotr_pk PRIMARY KEY (trid, kantor);


--
-- Name: tbl_ikdt_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikdt
    ADD CONSTRAINT tbl_ikdt_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_ikhd_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_ikrakitan_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikrakitan
    ADD CONSTRAINT tbl_ikrakitan_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_imdt_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imdt
    ADD CONSTRAINT tbl_imdt_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_imhd_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imhd
    ADD CONSTRAINT tbl_imhd_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_imrakitan_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imrakitan
    ADD CONSTRAINT tbl_imrakitan_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_item_ik_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_ik
    ADD CONSTRAINT tbl_item_ik_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_item_ikko_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_ikko
    ADD CONSTRAINT tbl_item_ikko_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_item_ikret_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_ikret
    ADD CONSTRAINT tbl_item_ikret_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_item_im_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_im
    ADD CONSTRAINT tbl_item_im_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_item_imretur_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_imret
    ADD CONSTRAINT tbl_item_imretur_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_item_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_pkey PRIMARY KEY (kodeitem);


--
-- Name: tbl_item_sa_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_sa
    ADD CONSTRAINT tbl_item_sa_pkey PRIMARY KEY (iddetailtrs);


--
-- Name: tbl_itemdisp_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemdisp
    ADD CONSTRAINT tbl_itemdisp_pkey PRIMARY KEY (iddiskon);


--
-- Name: tbl_itemhj_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemhj
    ADD CONSTRAINT tbl_itemhj_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_itemjenis_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemjenis
    ADD CONSTRAINT tbl_itemjenis_pkey PRIMARY KEY (jenis);


--
-- Name: tbl_itemketerangan_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemketerangan
    ADD CONSTRAINT tbl_itemketerangan_pkey PRIMARY KEY (kodeket, jenisket);


--
-- Name: tbl_itemmerek_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemmerek
    ADD CONSTRAINT tbl_itemmerek_pkey PRIMARY KEY (merek);


--
-- Name: tbl_itemopname_iddetail_key; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemopname
    ADD CONSTRAINT tbl_itemopname_iddetail_key UNIQUE (iddetail);


--
-- Name: tbl_itemopname_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemopname
    ADD CONSTRAINT tbl_itemopname_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_itempotongan_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itempotongan
    ADD CONSTRAINT tbl_itempotongan_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_itempromo_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itempromo
    ADD CONSTRAINT tbl_itempromo_pkey PRIMARY KEY (idpromo);


--
-- Name: tbl_itemrakitan_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemrakitan
    ADD CONSTRAINT tbl_itemrakitan_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_itemsatuan_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemsatuan
    ADD CONSTRAINT tbl_itemsatuan_pkey PRIMARY KEY (satuan);


--
-- Name: tbl_itemsatuanjml_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemsatuanjml
    ADD CONSTRAINT tbl_itemsatuanjml_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_itemserial_kotag_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemserial_kotag
    ADD CONSTRAINT tbl_itemserial_kotag_pkey PRIMARY KEY (noserial);


--
-- Name: tbl_itemserial_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemserial
    ADD CONSTRAINT tbl_itemserial_pkey PRIMARY KEY (noserial);


--
-- Name: tbl_itemserialmanage_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemserialmanage
    ADD CONSTRAINT tbl_itemserialmanage_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_itktdt_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itktdt
    ADD CONSTRAINT tbl_itktdt_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_itkthd_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_itrdt_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itrdt
    ADD CONSTRAINT tbl_itrdt_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_itrhd_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itrhd
    ADD CONSTRAINT tbl_itrhd_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_kantor_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_kantor
    ADD CONSTRAINT tbl_kantor_pkey PRIMARY KEY (kodekantor);


--
-- Name: tbl_kas_laci_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_kaslaci
    ADD CONSTRAINT tbl_kas_laci_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_kasktsetting_pk; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_kasktsetting
    ADD CONSTRAINT tbl_kasktsetting_pk PRIMARY KEY (kasktsetting);


--
-- Name: tbl_kategori_kas_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_kategori_kas
    ADD CONSTRAINT tbl_kategori_kas_pkey PRIMARY KEY (kodekategori);


--
-- Name: tbl_logaktivitas_akuntansi_copy_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_logaktivitas_impor
    ADD CONSTRAINT tbl_logaktivitas_akuntansi_copy_pkey PRIMARY KEY (id);


--
-- Name: tbl_logaktivitas_akuntansi_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_logaktivitas_akuntansi
    ADD CONSTRAINT tbl_logaktivitas_akuntansi_pkey PRIMARY KEY (id);


--
-- Name: tbl_logaktivitas_master_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_logaktivitas_master
    ADD CONSTRAINT tbl_logaktivitas_master_pkey PRIMARY KEY (id);


--
-- Name: tbl_logaktivitas_sistem_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_logaktivitas_sistem
    ADD CONSTRAINT tbl_logaktivitas_sistem_pkey PRIMARY KEY (id);


--
-- Name: tbl_logaktivitas_transaksi_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_logaktivitas_transaksi
    ADD CONSTRAINT tbl_logaktivitas_transaksi_pkey PRIMARY KEY (id);


--
-- Name: tbl_matauang_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_matauang
    ADD CONSTRAINT tbl_matauang_pkey PRIMARY KEY (matauang);


--
-- Name: tbl_ongkir_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ongkir
    ADD CONSTRAINT tbl_ongkir_pkey PRIMARY KEY (id);


--
-- Name: tbl_pengiriman_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pengiriman
    ADD CONSTRAINT tbl_pengiriman_pkey PRIMARY KEY (notrs);


--
-- Name: tbl_perkiraan_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_perkiraan
    ADD CONSTRAINT tbl_perkiraan_pkey PRIMARY KEY (kodeacc);


--
-- Name: tbl_perksetting_pk; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_perksetting
    ADD CONSTRAINT tbl_perksetting_pk PRIMARY KEY (acckantor, accsetting);


--
-- Name: tbl_pesandt_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesandt
    ADD CONSTRAINT tbl_pesandt_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_pesanhd_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanhd
    ADD CONSTRAINT tbl_pesanhd_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_pesanrakitan_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanrakitan
    ADD CONSTRAINT tbl_pesanrakitan_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_pointambil_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pointambil
    ADD CONSTRAINT tbl_pointambil_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_request_upload_queue_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_request_upload_queue
    ADD CONSTRAINT tbl_request_upload_queue_pkey PRIMARY KEY (idupload);


--
-- Name: tbl_supel_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_supel
    ADD CONSTRAINT tbl_supel_pkey PRIMARY KEY (kode, tipe);


--
-- Name: tbl_supel_subwil_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_supel_subwil
    ADD CONSTRAINT tbl_supel_subwil_pkey PRIMARY KEY (kode);


--
-- Name: tbl_supel_wil_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_supel_wil
    ADD CONSTRAINT tbl_supel_wil_pkey PRIMARY KEY (kode);


--
-- Name: tbl_supelgrup_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_supelgrup
    ADD CONSTRAINT tbl_supelgrup_pkey PRIMARY KEY (kgrup);


--
-- Name: tbl_tagihikdt_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikdt
    ADD CONSTRAINT tbl_tagihikdt_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_tagihikhd_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_tagihimdt_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimdt
    ADD CONSTRAINT tbl_tagihimdt_pkey PRIMARY KEY (iddetail);


--
-- Name: tbl_tagihimhd_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_pkey PRIMARY KEY (notransaksi);


--
-- Name: tbl_user_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_user
    ADD CONSTRAINT tbl_user_pkey PRIMARY KEY (userid);


--
-- Name: tbl_userg_pkey; Type: CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_userg
    ADD CONSTRAINT tbl_userg_pkey PRIMARY KEY (kelompok);


--
-- Name: acc_hpp; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX acc_hpp ON tbl_itrhd USING btree (acc_persediaan);


--
-- Name: acc_hutang; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX acc_hutang ON tbl_matauang USING btree (acc_hutang);


--
-- Name: acc_piutang; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX acc_piutang ON tbl_matauang USING btree (acc_piutang);


--
-- Name: iddetail1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX iddetail1 ON tbl_imdt USING btree (iddetail);


--
-- Name: iddetail1_tki; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX iddetail1_tki ON tbl_tagihimdt USING btree (iddetail);


--
-- Name: jenis; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX jenis ON tbl_item USING btree (jenis);


--
-- Name: kantordari; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kantordari ON tbl_ikhd USING btree (kantordari);


--
-- Name: kantordari1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kantordari1 ON tbl_itrhd USING btree (kantordari);


--
-- Name: kantordari_tko; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kantordari_tko ON tbl_tagihikhd USING btree (kantordari);


--
-- Name: kantordaritkt; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kantordaritkt ON tbl_itkthd USING btree (kantordari);


--
-- Name: kantortujuan; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kantortujuan ON tbl_imhd USING btree (kantortujuan);


--
-- Name: kantortujuan1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kantortujuan1 ON tbl_itrhd USING btree (kantortujuan);


--
-- Name: kantortujuan2; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kantortujuan2 ON tbl_pesanhd USING btree (kantortujuan);


--
-- Name: kantortujuan_tki; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kantortujuan_tki ON tbl_tagihimhd USING btree (kantortujuan);


--
-- Name: kode; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kode ON tbl_supel USING btree (kode);


--
-- Name: kodeacc; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeacc ON tbl_acckashd USING btree (kodeacc);


--
-- Name: kodeacc1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeacc1 ON tbl_itemopname USING btree (kodeacc);


--
-- Name: kodeacc_depo; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeacc_depo ON tbl_accdeposithd USING btree (kodeacc);


--
-- Name: kodeaccto; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeaccto ON tbl_acckashd USING btree (kodeaccto);


--
-- Name: kodeaccto_depo; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeaccto_depo ON tbl_accdeposithd USING btree (kodeaccto);


--
-- Name: kodeitem1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem1 ON tbl_ikdt USING btree (kodeitem);


--
-- Name: kodeitem10; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem10 ON tbl_itemsatuanjml USING btree (kodeitem);


--
-- Name: kodeitem12; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem12 ON tbl_itrdt USING btree (kodeitem);


--
-- Name: kodeitem13; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem13 ON tbl_pesandt USING btree (kodeitem);


--
-- Name: kodeitem1_tko; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem1_tko ON tbl_tagihikdt USING btree (kodeitem);


--
-- Name: kodeitem1tkt; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem1tkt ON tbl_itktdt USING btree (kodeitem);


--
-- Name: kodeitem2; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem2 ON tbl_ikrakitan USING btree (kodeitem);


--
-- Name: kodeitem3; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem3 ON tbl_imdt USING btree (kodeitem);


--
-- Name: kodeitem3_tki; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem3_tki ON tbl_tagihimdt USING btree (kodeitem);


--
-- Name: kodeitem4; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem4 ON tbl_imrakitan USING btree (kodeitem);


--
-- Name: kodeitem5; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem5 ON tbl_item_rekap USING btree (kodeitem);


--
-- Name: kodeitem6; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem6 ON tbl_item_sa USING btree (kodeitem);


--
-- Name: kodeitem7; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem7 ON tbl_itemhj USING btree (kodeitem);


--
-- Name: kodeitem8; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem8 ON tbl_itemopname USING btree (kodeitem);


--
-- Name: kodeitem8sm; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem8sm ON tbl_itemserialmanage USING btree (kodeitem);


--
-- Name: kodeitem9; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem9 ON tbl_itemrakitan USING btree (kodeitem, kodeitemrakitan);


--
-- Name: kodeitem_2; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitem_2 ON tbl_itemrakitan USING btree (kodeitem);


--
-- Name: kodeitemrakitan; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitemrakitan ON tbl_ikrakitan USING btree (kodeitemrakitan);


--
-- Name: kodeitemrakitan1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitemrakitan1 ON tbl_imrakitan USING btree (kodeitemrakitan);


--
-- Name: kodeitemrakitan2; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodeitemrakitan2 ON tbl_itemrakitan USING btree (kodeitemrakitan);


--
-- Name: kodekantor; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor ON tbl_acckashd USING btree (kodekantor);


--
-- Name: kodekantor1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor1 ON tbl_byrhutanghd USING btree (kodekantor);


--
-- Name: kodekantor10; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor10 ON tbl_kantor USING btree (kodekantor);


--
-- Name: kodekantor11; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor11 ON tbl_pesanhd USING btree (kodekantor);


--
-- Name: kodekantor1_kinhd; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor1_kinhd ON tbl_byrhutangkonsihd USING btree (kodekantor);


--
-- Name: kodekantor2; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor2 ON tbl_byrpiutanghd USING btree (kodekantor);


--
-- Name: kodekantor2_tko; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor2_tko ON tbl_byrpiutangkonsihd USING btree (kodekantor);


--
-- Name: kodekantor3; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor3 ON tbl_ikhd USING btree (kodekantor);


--
-- Name: kodekantor3_tko; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor3_tko ON tbl_tagihikhd USING btree (kodekantor);


--
-- Name: kodekantor3tkt; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor3tkt ON tbl_itkthd USING btree (kodekantor);


--
-- Name: kodekantor4; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor4 ON tbl_imhd USING btree (kodekantor);


--
-- Name: kodekantor4_tki; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor4_tki ON tbl_tagihimhd USING btree (kodekantor);


--
-- Name: kodekantor5; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor5 ON tbl_item_rekap USING btree (kodekantor);


--
-- Name: kodekantor6; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor6 ON tbl_item_sa USING btree (kodekantor);


--
-- Name: kodekantor7; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor7 ON tbl_itemopname USING btree (kodekantor);


--
-- Name: kodekantor7sm; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor7sm ON tbl_itemserialmanage USING btree (kodekantor);


--
-- Name: kodekantor9; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor9 ON tbl_itrhd USING btree (kodekantor);


--
-- Name: kodekantor_depo; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodekantor_depo ON tbl_accdeposithd USING btree (kodekantor);


--
-- Name: kodesales; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesales ON tbl_ikhd USING btree (kodesales);


--
-- Name: kodesales2; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesales2 ON tbl_ikhd USING btree (kodesales2);


--
-- Name: kodesales2tkt; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesales2tkt ON tbl_itkthd USING btree (kodesales2);


--
-- Name: kodesales3; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesales3 ON tbl_ikhd USING btree (kodesales3);


--
-- Name: kodesales3tkt; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesales3tkt ON tbl_itkthd USING btree (kodesales3);


--
-- Name: kodesalestkt; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesalestkt ON tbl_itkthd USING btree (kodesales);


--
-- Name: kodesupel1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesupel1 ON tbl_ikhd USING btree (kodesupel);


--
-- Name: kodesupel1_tko; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesupel1_tko ON tbl_tagihikhd USING btree (kodesupel);


--
-- Name: kodesupel1tkt; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesupel1tkt ON tbl_itkthd USING btree (kodesupel);


--
-- Name: kodesupel2; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesupel2 ON tbl_pesanhd USING btree (kodesupel);


--
-- Name: kodesupel_depo; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesupel_depo ON tbl_accdeposithd USING btree (kodesupel);


--
-- Name: kodesupplier; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesupplier ON tbl_byrhutanghd USING btree (kodesupel);


--
-- Name: kodesupplier1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesupplier1 ON tbl_byrpiutanghd USING btree (kodesupel);


--
-- Name: kodesupplier1_tko; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesupplier1_tko ON tbl_byrpiutangkonsihd USING btree (kodesupel);


--
-- Name: kodesupplier2; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesupplier2 ON tbl_imhd USING btree (kodesupel);


--
-- Name: kodesupplier2_tki; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesupplier2_tki ON tbl_tagihimhd USING btree (kodesupel);


--
-- Name: kodesupplier_kinhd; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX kodesupplier_kinhd ON tbl_byrhutangkonsihd USING btree (kodesupel);


--
-- Name: matauang; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang ON tbl_acc_sa USING btree (matauang);


--
-- Name: matauang1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang1 ON tbl_acckashd USING btree (matauang);


--
-- Name: matauang10; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang10 ON tbl_pesanhd USING btree (matauang);


--
-- Name: matauang1_depo; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang1_depo ON tbl_accdeposithd USING btree (matauang);


--
-- Name: matauang2; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang2 ON tbl_byrhutangdt USING btree (matauang);


--
-- Name: matauang2_kinhd; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang2_kinhd ON tbl_byrhutangkonsidt USING btree (matauang);


--
-- Name: matauang3; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang3 ON tbl_byrhutanghd USING btree (matauang);


--
-- Name: matauang3_kinhd; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang3_kinhd ON tbl_byrhutangkonsihd USING btree (matauang);


--
-- Name: matauang4; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang4 ON tbl_byrpiutangdt USING btree (matauang);


--
-- Name: matauang4_tko; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang4_tko ON tbl_byrpiutangkonsidt USING btree (matauang);


--
-- Name: matauang5; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang5 ON tbl_byrpiutanghd USING btree (matauang);


--
-- Name: matauang5_tko; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang5_tko ON tbl_byrpiutangkonsihd USING btree (matauang);


--
-- Name: matauang6; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang6 ON tbl_ikhd USING btree (matauang);


--
-- Name: matauang6_tko; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang6_tko ON tbl_tagihikhd USING btree (matauang);


--
-- Name: matauang6tkt; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang6tkt ON tbl_itkthd USING btree (matauang);


--
-- Name: matauang7; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang7 ON tbl_imhd USING btree (matauang);


--
-- Name: matauang7_tki; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang7_tki ON tbl_tagihimhd USING btree (matauang);


--
-- Name: matauang8; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang8 ON tbl_item USING btree (matauang);


--
-- Name: matauang9; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX matauang9 ON tbl_perkiraan USING btree (matauang);


--
-- Name: noretur; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX noretur ON tbl_rb_hutang USING btree (noretur);


--
-- Name: noretur1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX noretur1 ON tbl_rj_piutang USING btree (noretur);


--
-- Name: noserial; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX noserial ON tbl_itemserialdt USING btree (noserial);


--
-- Name: notransaksi; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notransaksi ON tbl_acckasdt USING btree (notransaksi);


--
-- Name: notransaksi1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notransaksi1 ON tbl_byrhutangdt USING btree (notransaksi);


--
-- Name: notransaksi1_kinhd; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notransaksi1_kinhd ON tbl_byrhutangkonsidt USING btree (notransaksi);


--
-- Name: notransaksi2; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notransaksi2 ON tbl_byrpiutangdt USING btree (notransaksi);


--
-- Name: notransaksi2_tko; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notransaksi2_tko ON tbl_byrpiutangkonsidt USING btree (notransaksi);


--
-- Name: notransaksi3; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notransaksi3 ON tbl_ikrakitan USING btree (notransaksi);


--
-- Name: notransaksi4; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notransaksi4 ON tbl_imrakitan USING btree (notransaksi);


--
-- Name: notransaksi5; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notransaksi5 ON tbl_itrdt USING btree (notransaksi);


--
-- Name: notransaksi6; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notransaksi6 ON tbl_pesandt USING btree (notransaksi);


--
-- Name: notransaksi_depo; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notransaksi_depo ON tbl_accdepositdt USING btree (notransaksi);


--
-- Name: notrs; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notrs ON tbl_rb_hutang USING btree (notrspot);


--
-- Name: notrs1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notrs1 ON tbl_rj_piutang USING btree (notrspot);


--
-- Name: notrsmasuk; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notrsmasuk ON tbl_byrhutangdt USING btree (notrsmasuk);


--
-- Name: notrsmasuk1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notrsmasuk1 ON tbl_byrpiutangdt USING btree (notrsmasuk);


--
-- Name: notrsmasuk1_tko; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notrsmasuk1_tko ON tbl_byrpiutangkonsidt USING btree (notrsmasuk);


--
-- Name: notrsmasuk_kinhd; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX notrsmasuk_kinhd ON tbl_byrhutangkonsidt USING btree (notrsmasuk);


--
-- Name: satuan; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX satuan ON tbl_item USING btree (satuan);


--
-- Name: satuan1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX satuan1 ON tbl_item_sa USING btree (satuan);


--
-- Name: satuan2; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX satuan2 ON tbl_itemopname USING btree (satuan);


--
-- Name: satuan2sm; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX satuan2sm ON tbl_itemserialmanage USING btree (satuan);


--
-- Name: satuan3; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX satuan3 ON tbl_itemsatuanjml USING btree (satuan);


--
-- Name: satuan4; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX satuan4 ON tbl_itrdt USING btree (satuan);


--
-- Name: satuankonversi; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX satuankonversi ON tbl_itemsatuan USING btree (satuankonversi);


--
-- Name: tbl_accjurnal_notrs; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_accjurnal_notrs ON tbl_accjurnal USING btree (notransaksi);


--
-- Name: tbl_belidt_belihd1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_belidt_belihd1 ON tbl_imdt USING btree (notransaksi);


--
-- Name: tbl_belidt_belihd1_tki; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_belidt_belihd1_tki ON tbl_tagihimdt USING btree (notransaksi);


--
-- Name: tbl_ikdt_ikhd; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_ikdt_ikhd ON tbl_ikdt USING btree (notransaksi);


--
-- Name: tbl_ikdt_ikhd_tko; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_ikdt_ikhd_tko ON tbl_tagihikdt USING btree (notransaksi);


--
-- Name: tbl_ikrakitan_detailtrs1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_ikrakitan_detailtrs1 ON tbl_ikrakitan USING btree (iddetailtrs);


--
-- Name: tbl_ikrakitan_detailtrs2; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_ikrakitan_detailtrs2 ON tbl_imrakitan USING btree (iddetailtrs);


--
-- Name: tbl_item_ik_iddetailim; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_item_ik_iddetailim ON tbl_item_ik USING btree (iddetailim);


--
-- Name: tbl_item_ik_iddetailtrs; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_item_ik_iddetailtrs ON tbl_item_ik USING btree (iddetailtrs);


--
-- Name: tbl_item_ik_notrs; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_item_ik_notrs ON tbl_item_ik USING btree (notransaksi);


--
-- Name: tbl_item_ikko_iddetail; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_item_ikko_iddetail ON tbl_item_ikko USING btree (notransaksi, iddetailtrs, iddetailik);


--
-- Name: tbl_item_im_iddetailtrs; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_item_im_iddetailtrs ON tbl_item_im USING btree (iddetailtrs);


--
-- Name: tbl_item_im_notrs; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_item_im_notrs ON tbl_item_im USING btree (notransaksi);


--
-- Name: tbl_itemserial_index; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_itemserial_index ON tbl_itemserial USING btree (kodeitem, kodekantor, tipe, notransaksi);


--
-- Name: tbl_itemserialdt_index; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_itemserialdt_index ON tbl_itemserialdt USING btree (iddetail, notransaksi, tipe);


--
-- Name: tbl_itktdt_itkthdtkt; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_itktdt_itkthdtkt ON tbl_itktdt USING btree (notransaksi);


--
-- Name: tbl_supel_kode_key; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE UNIQUE INDEX tbl_supel_kode_key ON tbl_supel USING btree (kode);


--
-- Name: tbl_supplier_fk_mu1; Type: INDEX; Schema: public; Owner: sysi5adm
--

CREATE INDEX tbl_supplier_fk_mu1 ON tbl_supel USING btree (matauang);


--
-- Name: piutang_tkt_blok_delete; Type: TRIGGER; Schema: public; Owner: sysi5adm
--

CREATE TRIGGER piutang_tkt_blok_delete BEFORE DELETE ON tbl_itkthd FOR EACH ROW EXECUTE PROCEDURE piutang_trs_blok_delete();


--
-- Name: piutang_trs_blok_delete; Type: TRIGGER; Schema: public; Owner: sysi5adm
--

CREATE TRIGGER piutang_trs_blok_delete BEFORE DELETE ON tbl_ikhd FOR EACH ROW EXECUTE PROCEDURE piutang_trs_blok_delete();


--
-- Name: tbl_ikhd_update_notrs; Type: TRIGGER; Schema: public; Owner: sysi5adm
--

CREATE TRIGGER tbl_ikhd_update_notrs AFTER UPDATE ON tbl_ikhd FOR EACH ROW EXECUTE PROCEDURE trg_update_ikhd_notrs();


--
-- Name: tbl_imhd_update_notrs; Type: TRIGGER; Schema: public; Owner: sysi5adm
--

CREATE TRIGGER tbl_imhd_update_notrs AFTER UPDATE ON tbl_imhd FOR EACH ROW EXECUTE PROCEDURE trg_update_imhd_notrs();


--
-- Name: tbl_itkthd_update_notrs; Type: TRIGGER; Schema: public; Owner: sysi5adm
--

CREATE TRIGGER tbl_itkthd_update_notrs AFTER UPDATE ON tbl_itkthd FOR EACH ROW EXECUTE PROCEDURE trg_update_tkthd_notrs();


--
-- Name: trg_update_hpp; Type: TRIGGER; Schema: public; Owner: sysi5adm
--

CREATE TRIGGER trg_update_hpp AFTER UPDATE OF hargadasar ON tbl_item_im FOR EACH ROW EXECUTE PROCEDURE trg_update_hpp();


--
-- Name: kodeacc_key; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_kantor
    ADD CONSTRAINT kodeacc_key FOREIGN KEY (kodeacc) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: no_transaksi; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_kaslacidt
    ADD CONSTRAINT no_transaksi FOREIGN KEY (notransaksi) REFERENCES tbl_kaslaci(notransaksi) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_acc_sa_kodeacc; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_acc_sa
    ADD CONSTRAINT tbl_acc_sa_kodeacc FOREIGN KEY (kodeacc) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_acc_sa_matauang; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_acc_sa
    ADD CONSTRAINT tbl_acc_sa_matauang FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_accdepodt_hd; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accdepositdt
    ADD CONSTRAINT tbl_accdepodt_hd FOREIGN KEY (notransaksi) REFERENCES tbl_accdeposithd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_accdepodt_kodeacc; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accdepositdt
    ADD CONSTRAINT tbl_accdepodt_kodeacc FOREIGN KEY (kodeacc) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_accdepodt_matauang; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accdepositdt
    ADD CONSTRAINT tbl_accdepodt_matauang FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_accdepohd_acc1; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accdeposithd
    ADD CONSTRAINT tbl_accdepohd_acc1 FOREIGN KEY (kodeacc) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_accdepohd_acc2; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accdeposithd
    ADD CONSTRAINT tbl_accdepohd_acc2 FOREIGN KEY (kodeaccto) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_accdepohd_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accdeposithd
    ADD CONSTRAINT tbl_accdepohd_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_accdepohd_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accdeposithd
    ADD CONSTRAINT tbl_accdepohd_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_accdepohd_supel; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accdeposithd
    ADD CONSTRAINT tbl_accdepohd_supel FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_accjurnal_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accjurnal
    ADD CONSTRAINT tbl_accjurnal_kantor FOREIGN KEY (kantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_accjurnal_kategori_kas; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accjurnal
    ADD CONSTRAINT tbl_accjurnal_kategori_kas FOREIGN KEY (kategori_kas) REFERENCES tbl_kategori_kas(kodekategori) ON UPDATE CASCADE;


--
-- Name: tbl_accjurnal_kodeacc; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accjurnal
    ADD CONSTRAINT tbl_accjurnal_kodeacc FOREIGN KEY (kodeacc) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_accjurnal_matauang; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_accjurnal
    ADD CONSTRAINT tbl_accjurnal_matauang FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_acckasdt_hd; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_acckasdt
    ADD CONSTRAINT tbl_acckasdt_hd FOREIGN KEY (notransaksi) REFERENCES tbl_acckashd(notransaksi) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_acckasdt_kategori_kas; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_acckasdt
    ADD CONSTRAINT tbl_acckasdt_kategori_kas FOREIGN KEY (kategori_kas) REFERENCES tbl_kategori_kas(kodekategori) ON UPDATE CASCADE;


--
-- Name: tbl_acckasdt_kodeacc; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_acckasdt
    ADD CONSTRAINT tbl_acckasdt_kodeacc FOREIGN KEY (kodeacc) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_acckasdt_matauang; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_acckasdt
    ADD CONSTRAINT tbl_acckasdt_matauang FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_acckashd_acc1; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_acckashd
    ADD CONSTRAINT tbl_acckashd_acc1 FOREIGN KEY (kodeacc) REFERENCES tbl_perkiraan(kodeacc) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_acckashd_acc2; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_acckashd
    ADD CONSTRAINT tbl_acckashd_acc2 FOREIGN KEY (kodeaccto) REFERENCES tbl_perkiraan(kodeacc) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_acckashd_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_acckashd
    ADD CONSTRAINT tbl_acckashd_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_acckashd_kategori_kas; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_acckashd
    ADD CONSTRAINT tbl_acckashd_kategori_kas FOREIGN KEY (kategori_kas) REFERENCES tbl_kategori_kas(kodekategori) ON UPDATE CASCADE;


--
-- Name: tbl_acckashd_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_acckashd
    ADD CONSTRAINT tbl_acckashd_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_alamatkirim_supel; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_alamatkirim
    ADD CONSTRAINT tbl_alamatkirim_supel FOREIGN KEY (kode_supel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_bank_acc_kd; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_bank
    ADD CONSTRAINT tbl_bank_acc_kd FOREIGN KEY (acc_kd) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_bank_acc_kk; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_bank
    ADD CONSTRAINT tbl_bank_acc_kk FOREIGN KEY (acc_kk) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_belidt_belihd; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imdt
    ADD CONSTRAINT tbl_belidt_belihd FOREIGN KEY (notransaksi) REFERENCES tbl_imhd(notransaksi) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_belidt_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imdt
    ADD CONSTRAINT tbl_belidt_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_byrhutangdt_fk; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangdt
    ADD CONSTRAINT tbl_byrhutangdt_fk FOREIGN KEY (notransaksi) REFERENCES tbl_byrhutanghd(notransaksi) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_byrhutangdt_fk_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangdt
    ADD CONSTRAINT tbl_byrhutangdt_fk_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_byrhutangdt_im; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangdt
    ADD CONSTRAINT tbl_byrhutangdt_im FOREIGN KEY (notrsmasuk) REFERENCES tbl_imhd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_byrhutanghd_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutanghd
    ADD CONSTRAINT tbl_byrhutanghd_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_byrhutanghd_kodeacc; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutanghd
    ADD CONSTRAINT tbl_byrhutanghd_kodeacc FOREIGN KEY (acc_bayar) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_byrhutanghd_kodeacc_pot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutanghd
    ADD CONSTRAINT tbl_byrhutanghd_kodeacc_pot FOREIGN KEY (acc_pot) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_byrhutanghd_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutanghd
    ADD CONSTRAINT tbl_byrhutanghd_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_byrhutanghd_supel; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutanghd
    ADD CONSTRAINT tbl_byrhutanghd_supel FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_byrhutangitem_header; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangitem
    ADD CONSTRAINT tbl_byrhutangitem_header FOREIGN KEY (notransaksi) REFERENCES tbl_byrhutanghd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_byrhutangitem_hutangdt; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangitem
    ADD CONSTRAINT tbl_byrhutangitem_hutangdt FOREIGN KEY (iddetail) REFERENCES tbl_byrhutangdt(iddetail) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_byrhutangitem_kodeitem; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangitem
    ADD CONSTRAINT tbl_byrhutangitem_kodeitem FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE;


--
-- Name: tbl_byrhutangkonsihd_kodeacc_pot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangkonsihd
    ADD CONSTRAINT tbl_byrhutangkonsihd_kodeacc_pot FOREIGN KEY (acc_pot) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_byrkomisislsdt_fk; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrkomisislsdt
    ADD CONSTRAINT tbl_byrkomisislsdt_fk FOREIGN KEY (notransaksi) REFERENCES tbl_byrkomisislshd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_byrkomisislsdt_fk_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrkomisislsdt
    ADD CONSTRAINT tbl_byrkomisislsdt_fk_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_byrkomisislshd_acc_komisi_sales; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrkomisislshd
    ADD CONSTRAINT tbl_byrkomisislshd_acc_komisi_sales FOREIGN KEY (acc_komisi_sales) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_byrkomisislshd_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrkomisislshd
    ADD CONSTRAINT tbl_byrkomisislshd_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_byrkomisislshd_kodeacc; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrkomisislshd
    ADD CONSTRAINT tbl_byrkomisislshd_kodeacc FOREIGN KEY (acc_bayar) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_byrkomisislshd_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrkomisislshd
    ADD CONSTRAINT tbl_byrkomisislshd_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_byrkomisislshd_supel; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrkomisislshd
    ADD CONSTRAINT tbl_byrkomisislshd_supel FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_byrkonsiindt_matauang_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangkonsidt
    ADD CONSTRAINT tbl_byrkonsiindt_matauang_fkey FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_byrkonsiindt_notransaksi_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangkonsidt
    ADD CONSTRAINT tbl_byrkonsiindt_notransaksi_fkey FOREIGN KEY (notransaksi) REFERENCES tbl_byrhutangkonsihd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_byrkonsiindt_notrsmasuk_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangkonsidt
    ADD CONSTRAINT tbl_byrkonsiindt_notrsmasuk_fkey FOREIGN KEY (notrsmasuk) REFERENCES tbl_tagihimhd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_byrkonsiinhd_acc_bayar_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangkonsihd
    ADD CONSTRAINT tbl_byrkonsiinhd_acc_bayar_fkey FOREIGN KEY (acc_bayar) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_byrkonsiinhd_kodekantor_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangkonsihd
    ADD CONSTRAINT tbl_byrkonsiinhd_kodekantor_fkey FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_byrkonsiinhd_kodesupel_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangkonsihd
    ADD CONSTRAINT tbl_byrkonsiinhd_kodesupel_fkey FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_byrkonsiinhd_matauang_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrhutangkonsihd
    ADD CONSTRAINT tbl_byrkonsiinhd_matauang_fkey FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutangdt_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutangdt
    ADD CONSTRAINT tbl_byrpiutangdt_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutangdt_notrs; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutangdt
    ADD CONSTRAINT tbl_byrpiutangdt_notrs FOREIGN KEY (notransaksi) REFERENCES tbl_byrpiutanghd(notransaksi) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutanghd_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutanghd
    ADD CONSTRAINT tbl_byrpiutanghd_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutanghd_kodeacc; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutanghd
    ADD CONSTRAINT tbl_byrpiutanghd_kodeacc FOREIGN KEY (acc_bayar) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutanghd_kodeacc_pot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutanghd
    ADD CONSTRAINT tbl_byrpiutanghd_kodeacc_pot FOREIGN KEY (acc_pot) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutanghd_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutanghd
    ADD CONSTRAINT tbl_byrpiutanghd_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutanghd_supel; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutanghd
    ADD CONSTRAINT tbl_byrpiutanghd_supel FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutangkonsidt_matauang_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutangkonsidt
    ADD CONSTRAINT tbl_byrpiutangkonsidt_matauang_fkey FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutangkonsidt_notransaksi_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutangkonsidt
    ADD CONSTRAINT tbl_byrpiutangkonsidt_notransaksi_fkey FOREIGN KEY (notransaksi) REFERENCES tbl_byrpiutangkonsihd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutangkonsidt_notrsmasuk_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutangkonsidt
    ADD CONSTRAINT tbl_byrpiutangkonsidt_notrsmasuk_fkey FOREIGN KEY (notrsmasuk) REFERENCES tbl_tagihikhd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutangkonsihd_acc_bayar_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutangkonsihd
    ADD CONSTRAINT tbl_byrpiutangkonsihd_acc_bayar_fkey FOREIGN KEY (acc_bayar) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutangkonsihd_kodeacc_pot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutangkonsihd
    ADD CONSTRAINT tbl_byrpiutangkonsihd_kodeacc_pot FOREIGN KEY (acc_pot) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutangkonsihd_kodekantor_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutangkonsihd
    ADD CONSTRAINT tbl_byrpiutangkonsihd_kodekantor_fkey FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutangkonsihd_kodesupel_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutangkonsihd
    ADD CONSTRAINT tbl_byrpiutangkonsihd_kodesupel_fkey FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_byrpiutangkonsihd_matauang_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_byrpiutangkonsihd
    ADD CONSTRAINT tbl_byrpiutangkonsihd_matauang_fkey FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_emoney_acc_prod; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_emoney
    ADD CONSTRAINT tbl_emoney_acc_prod FOREIGN KEY (acc_prod) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_formatnotr_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_formatnotr
    ADD CONSTRAINT tbl_formatnotr_kantor FOREIGN KEY (kantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_hupi_sa_acc; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_hupi_sa
    ADD CONSTRAINT tbl_hupi_sa_acc FOREIGN KEY (kode_acc) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_hupi_sa_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_hupi_sa
    ADD CONSTRAINT tbl_hupi_sa_mu FOREIGN KEY (kodemu) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_hupi_sa_supel; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_hupi_sa
    ADD CONSTRAINT tbl_hupi_sa_supel FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_ikdt_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikdt
    ADD CONSTRAINT tbl_ikdt_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_ikdt_notransaksi; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikdt
    ADD CONSTRAINT tbl_ikdt_notransaksi FOREIGN KEY (notransaksi) REFERENCES tbl_ikhd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_ikdt_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikdt
    ADD CONSTRAINT tbl_ikdt_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_accdebit; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_accdebit FOREIGN KEY (acc_debit) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_accdppsn; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_accdppsn FOREIGN KEY (acc_dppesanan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_accemoney; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_accemoney FOREIGN KEY (acc_emoney) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_acckk; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_acckk FOREIGN KEY (acc_kk) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_accpendpembulatan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_accpendpembulatan FOREIGN KEY (acc_pend_pembulatan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_accpot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_accpot FOREIGN KEY (acc_potongan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_accsales; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_accsales FOREIGN KEY (acc_sales) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_bank_kd; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_bank_kd FOREIGN KEY (byr_debit_bank) REFERENCES tbl_bank(kodebank) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_bank_kk; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_bank_kk FOREIGN KEY (byr_kk_bank) REFERENCES tbl_bank(kodebank) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_biaya; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_biaya FOREIGN KEY (acc_biayalain) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_biaya_pot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_biaya_pot FOREIGN KEY (acc_biaya_pot) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_emoney_prod; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_emoney_prod FOREIGN KEY (byr_emoney_prod) REFERENCES tbl_emoney(kodeprod) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_hpp; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_hpp FOREIGN KEY (acc_hpp) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_kantordari; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_kantordari FOREIGN KEY (kantordari) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_kredit; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_kredit FOREIGN KEY (acc_kredit) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_pajak; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_pajak FOREIGN KEY (acc_pajak) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_pajakpph23; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_pajakpph23 FOREIGN KEY (acc_pajakpph23) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_pajakppnbm; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_pajakppnbm FOREIGN KEY (acc_pajakppnbm) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_retur; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_retur FOREIGN KEY (notrsretur) REFERENCES tbl_ikhd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_sales; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_sales FOREIGN KEY (kodesales) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_sales2; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_sales2 FOREIGN KEY (kodesales2) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_sales3; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_sales3 FOREIGN KEY (kodesales3) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_sales4; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_sales4 FOREIGN KEY (kodesales4) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_supel; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_supel FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_supel; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_point_sa
    ADD CONSTRAINT tbl_ikhd_supel FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_ikhd_tunai; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikhd
    ADD CONSTRAINT tbl_ikhd_tunai FOREIGN KEY (acc_tunai) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_ikrakitan_detailtrs; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikrakitan
    ADD CONSTRAINT tbl_ikrakitan_detailtrs FOREIGN KEY (iddetailtrs) REFERENCES tbl_ikdt(iddetail) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_ikrakitan_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikrakitan
    ADD CONSTRAINT tbl_ikrakitan_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_ikrakitan_notrs; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikrakitan
    ADD CONSTRAINT tbl_ikrakitan_notrs FOREIGN KEY (notransaksi) REFERENCES tbl_ikhd(notransaksi) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_ikrakitan_rakitan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikrakitan
    ADD CONSTRAINT tbl_ikrakitan_rakitan FOREIGN KEY (kodeitemrakitan) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_ikrakitan_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_ikrakitan
    ADD CONSTRAINT tbl_ikrakitan_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE;


--
-- Name: tbl_imdt_fk_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imdt
    ADD CONSTRAINT tbl_imdt_fk_kantor FOREIGN KEY (sakantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_imdt_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imdt
    ADD CONSTRAINT tbl_imdt_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE;


--
-- Name: tbl_imhd_accbiaya; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imhd
    ADD CONSTRAINT tbl_imhd_accbiaya FOREIGN KEY (acc_biayalain) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_imhd_accdppsn; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imhd
    ADD CONSTRAINT tbl_imhd_accdppsn FOREIGN KEY (acc_dppesanan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_imhd_acchpp; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imhd
    ADD CONSTRAINT tbl_imhd_acchpp FOREIGN KEY (acc_hpp) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_imhd_acckredit; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imhd
    ADD CONSTRAINT tbl_imhd_acckredit FOREIGN KEY (acc_kredit) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_imhd_accpajak; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imhd
    ADD CONSTRAINT tbl_imhd_accpajak FOREIGN KEY (acc_pajak) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_imhd_accpot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imhd
    ADD CONSTRAINT tbl_imhd_accpot FOREIGN KEY (acc_potongan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_imhd_acctunai; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imhd
    ADD CONSTRAINT tbl_imhd_acctunai FOREIGN KEY (acc_tunai) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_imhd_biaya_pot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imhd
    ADD CONSTRAINT tbl_imhd_biaya_pot FOREIGN KEY (acc_biaya_pot) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_imhd_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imhd
    ADD CONSTRAINT tbl_imhd_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_imhd_kantortjn; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imhd
    ADD CONSTRAINT tbl_imhd_kantortjn FOREIGN KEY (kantortujuan) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_imhd_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imhd
    ADD CONSTRAINT tbl_imhd_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_imhd_retur; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imhd
    ADD CONSTRAINT tbl_imhd_retur FOREIGN KEY (notrsretur) REFERENCES tbl_imhd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_imhd_supel; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imhd
    ADD CONSTRAINT tbl_imhd_supel FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_imrakitan_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imrakitan
    ADD CONSTRAINT tbl_imrakitan_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_imrakitan_notrs; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imrakitan
    ADD CONSTRAINT tbl_imrakitan_notrs FOREIGN KEY (notransaksi) REFERENCES tbl_imhd(notransaksi) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_imrakitan_rakitan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_imrakitan
    ADD CONSTRAINT tbl_imrakitan_rakitan FOREIGN KEY (kodeitemrakitan) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_item_acchpp; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_acchpp FOREIGN KEY (acc_hpp) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_item_accjasa; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_accjasa FOREIGN KEY (acc_jasa) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_item_accnoninv; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_accnoninv FOREIGN KEY (acc_noninventory) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_item_accpendpt; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_accpendpt FOREIGN KEY (acc_pendapatan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_item_accpersdn; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_accpersdn FOREIGN KEY (acc_persediaan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_item_bahanbaku; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_bahanbaku FOREIGN KEY (acc_perbahanbaku) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_item_dept_gudang; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_dept_gudang FOREIGN KEY (dept) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_item_ik_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_ik
    ADD CONSTRAINT tbl_item_ik_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_item_ik_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_ik
    ADD CONSTRAINT tbl_item_ik_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) MATCH FULL ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_item_ik_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_ik
    ADD CONSTRAINT tbl_item_ik_satuan FOREIGN KEY (satuandasar) REFERENCES tbl_itemsatuan(satuan) MATCH FULL ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_item_ikko_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_ikko
    ADD CONSTRAINT tbl_item_ikko_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_item_ikret_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_ikret
    ADD CONSTRAINT tbl_item_ikret_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_item_im_fk; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_im
    ADD CONSTRAINT tbl_item_im_fk FOREIGN KEY (satuandasar) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_item_im_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_im
    ADD CONSTRAINT tbl_item_im_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_item_im_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_im
    ADD CONSTRAINT tbl_item_im_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_item_im_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_im
    ADD CONSTRAINT tbl_item_im_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_item_imret_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_imret
    ADD CONSTRAINT tbl_item_imret_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_item_jenis; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_jenis FOREIGN KEY (jenis) REFERENCES tbl_itemjenis(jenis) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_item_matauang; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_matauang FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_item_merek; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_merek FOREIGN KEY (merek) REFERENCES tbl_itemmerek(merek) ON UPDATE CASCADE;


--
-- Name: tbl_item_overhead; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_overhead FOREIGN KEY (acc_byoverhead) REFERENCES tbl_perkiraan(kodeacc);


--
-- Name: tbl_item_rekap_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_rekap
    ADD CONSTRAINT tbl_item_rekap_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_item_rekap_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_rekap
    ADD CONSTRAINT tbl_item_rekap_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_item_rekap_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_rekap
    ADD CONSTRAINT tbl_item_rekap_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE;


--
-- Name: tbl_item_sa_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_sa
    ADD CONSTRAINT tbl_item_sa_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_item_sa_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_sa
    ADD CONSTRAINT tbl_item_sa_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_item_sa_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item_sa
    ADD CONSTRAINT tbl_item_sa_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_item_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_item_supplier; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_supplier FOREIGN KEY (supplier1) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_item_tenagakerja; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_item
    ADD CONSTRAINT tbl_item_tenagakerja FOREIGN KEY (acc_bytenagakerja) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itemdisp_jenis_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemdisp
    ADD CONSTRAINT tbl_itemdisp_jenis_fkey FOREIGN KEY (jenis) REFERENCES tbl_itemjenis(jenis) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itemdisp_merek_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemdisp
    ADD CONSTRAINT tbl_itemdisp_merek_fkey FOREIGN KEY (merek) REFERENCES tbl_itemmerek(merek) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itemdispdt_iddiskon_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemdispdt
    ADD CONSTRAINT tbl_itemdispdt_iddiskon_fkey FOREIGN KEY (iddiskon) REFERENCES tbl_itemdisp(iddiskon) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itemdispdt_kodeitem_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemdispdt
    ADD CONSTRAINT tbl_itemdispdt_kodeitem_fkey FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itemdispdt_satuan_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemdispdt
    ADD CONSTRAINT tbl_itemdispdt_satuan_fkey FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itemhj_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemhj
    ADD CONSTRAINT tbl_itemhj_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itemhj_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemhj
    ADD CONSTRAINT tbl_itemhj_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE;


--
-- Name: tbl_itemopname_acc; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemopname
    ADD CONSTRAINT tbl_itemopname_acc FOREIGN KEY (kodeacc) REFERENCES tbl_perkiraan(kodeacc) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_itemopname_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemopname
    ADD CONSTRAINT tbl_itemopname_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_itemopname_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemopname
    ADD CONSTRAINT tbl_itemopname_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_itemopname_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemopname
    ADD CONSTRAINT tbl_itemopname_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_itempotongan_grup; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itempotongan
    ADD CONSTRAINT tbl_itempotongan_grup FOREIGN KEY (kodegrup) REFERENCES tbl_supelgrup(kgrup) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itempotongan_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itempotongan
    ADD CONSTRAINT tbl_itempotongan_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itempromo_jenis_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itempromo
    ADD CONSTRAINT tbl_itempromo_jenis_fkey FOREIGN KEY (jenis) REFERENCES tbl_itemjenis(jenis) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itempromo_merek_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itempromo
    ADD CONSTRAINT tbl_itempromo_merek_fkey FOREIGN KEY (merek) REFERENCES tbl_itemmerek(merek) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itempromodt_idpromo_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itempromodt
    ADD CONSTRAINT tbl_itempromodt_idpromo_fkey FOREIGN KEY (idpromo) REFERENCES tbl_itempromo(idpromo) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itempromodt_kodeitem_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itempromodt
    ADD CONSTRAINT tbl_itempromodt_kodeitem_fkey FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itempromodt_satuangratis_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itempromodt
    ADD CONSTRAINT tbl_itempromodt_satuangratis_fkey FOREIGN KEY (satuangratis) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itempromodt_satuanjual_fkey; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itempromodt
    ADD CONSTRAINT tbl_itempromodt_satuanjual_fkey FOREIGN KEY (satuanjual) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itemrakitan_fk; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemrakitan
    ADD CONSTRAINT tbl_itemrakitan_fk FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE;


--
-- Name: tbl_itemrakitan_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemrakitan
    ADD CONSTRAINT tbl_itemrakitan_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itemrakitan_itemsub; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemrakitan
    ADD CONSTRAINT tbl_itemrakitan_itemsub FOREIGN KEY (kodeitemrakitan) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itemsatuanjml_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemsatuanjml
    ADD CONSTRAINT tbl_itemsatuanjml_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itemsatuanjml_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemsatuanjml
    ADD CONSTRAINT tbl_itemsatuanjml_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_itemserial_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemserial
    ADD CONSTRAINT tbl_itemserial_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itemserial_kodeitem; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemserial
    ADD CONSTRAINT tbl_itemserial_kodeitem FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE;


--
-- Name: tbl_itemserialdt_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemserialdt
    ADD CONSTRAINT tbl_itemserialdt_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itemserialdt_kodeitem; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemserialdt
    ADD CONSTRAINT tbl_itemserialdt_kodeitem FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itemserialkotag_kodeitem; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemserial_kotag
    ADD CONSTRAINT tbl_itemserialkotag_kodeitem FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE;


--
-- Name: tbl_itemsermanage_iddetail_key; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemserialmanage
    ADD CONSTRAINT tbl_itemsermanage_iddetail_key FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE;


--
-- Name: tbl_itemsermanage_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemserialmanage
    ADD CONSTRAINT tbl_itemsermanage_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE;


--
-- Name: tbl_itemsermanage_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemserialmanage
    ADD CONSTRAINT tbl_itemsermanage_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_itemstok_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemstok
    ADD CONSTRAINT tbl_itemstok_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_itemstok_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itemstok
    ADD CONSTRAINT tbl_itemstok_kantor FOREIGN KEY (kantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_ithd_acchpp; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itrhd
    ADD CONSTRAINT tbl_ithd_acchpp FOREIGN KEY (acc_persediaan) REFERENCES tbl_perkiraan(kodeacc) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_itktdt_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itktdt
    ADD CONSTRAINT tbl_itktdt_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE;


--
-- Name: tbl_itktdt_notransaksi; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itktdt
    ADD CONSTRAINT tbl_itktdt_notransaksi FOREIGN KEY (notransaksi) REFERENCES tbl_itkthd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_itktdt_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itktdt
    ADD CONSTRAINT tbl_itktdt_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_accdebit; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_accdebit FOREIGN KEY (acc_debit) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_accdppsn; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_accdppsn FOREIGN KEY (acc_dppesanan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_accemoney; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_accemoney FOREIGN KEY (acc_emoney) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_acckk; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_acckk FOREIGN KEY (acc_kk) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_accpot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_accpot FOREIGN KEY (acc_potongan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_accsales; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_accsales FOREIGN KEY (acc_sales) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_bank_kd; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_bank_kd FOREIGN KEY (byr_debit_bank) REFERENCES tbl_bank(kodebank) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_bank_kk; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_bank_kk FOREIGN KEY (byr_kk_bank) REFERENCES tbl_bank(kodebank) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_biaya; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_biaya FOREIGN KEY (acc_biayalain) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_biaya_pot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_biaya_pot FOREIGN KEY (acc_biaya_pot) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_emoney_prod; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_emoney_prod FOREIGN KEY (byr_emoney_prod) REFERENCES tbl_emoney(kodeprod) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_hpp; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_hpp FOREIGN KEY (acc_hpp) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_kantordari; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_kantordari FOREIGN KEY (kantordari) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_kredit; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_kredit FOREIGN KEY (acc_kredit) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_pajak_keluar; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_pajak_keluar FOREIGN KEY (acc_pajak) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_pajak_masuk; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_pajak_masuk FOREIGN KEY (acc_pajak_in) REFERENCES tbl_perkiraan(kodeacc);


--
-- Name: tbl_itkthd_pajakpph23; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_pajakpph23 FOREIGN KEY (acc_pajakpph23) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_pajakppnbm; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_pajakppnbm FOREIGN KEY (acc_pajakppnbm) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_retur; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_retur FOREIGN KEY (notrsretur) REFERENCES tbl_ikhd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_sales; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_sales FOREIGN KEY (kodesales) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_sales2; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_sales2 FOREIGN KEY (kodesales2) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_sales3; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_sales3 FOREIGN KEY (kodesales3) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_sales4; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_sales4 FOREIGN KEY (kodesales4) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_supel; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_supel FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_itkthd_tunai; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itkthd
    ADD CONSTRAINT tbl_itkthd_tunai FOREIGN KEY (acc_tunai) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_itrdt_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itrdt
    ADD CONSTRAINT tbl_itrdt_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_itrdt_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itrdt
    ADD CONSTRAINT tbl_itrdt_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_itrdt_trhd; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itrdt
    ADD CONSTRAINT tbl_itrdt_trhd FOREIGN KEY (notransaksi) REFERENCES tbl_itrhd(notransaksi) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_itrhd_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itrhd
    ADD CONSTRAINT tbl_itrhd_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_itrhd_kantordari; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itrhd
    ADD CONSTRAINT tbl_itrhd_kantordari FOREIGN KEY (kantordari) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_itrhd_kantortujuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_itrhd
    ADD CONSTRAINT tbl_itrhd_kantortujuan FOREIGN KEY (kantortujuan) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_kasktsetting_kategori; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_kasktsetting
    ADD CONSTRAINT tbl_kasktsetting_kategori FOREIGN KEY (kodekategori) REFERENCES tbl_kategori_kas(kodekategori) ON UPDATE CASCADE ON DELETE SET NULL;


--
-- Name: tbl_mu_ratesa_fk; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_mu_ratesa
    ADD CONSTRAINT tbl_mu_ratesa_fk FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_orderbelidt_fk_tblitem; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesandt
    ADD CONSTRAINT tbl_orderbelidt_fk_tblitem FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_perkiraan_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_perkiraan
    ADD CONSTRAINT tbl_perkiraan_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_perkiraan_parent; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_perkiraan
    ADD CONSTRAINT tbl_perkiraan_parent FOREIGN KEY (parentacc) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_perksetting_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_perksetting
    ADD CONSTRAINT tbl_perksetting_kantor FOREIGN KEY (acckantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_perksetting_perkiraan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_perksetting
    ADD CONSTRAINT tbl_perksetting_perkiraan FOREIGN KEY (kodeacc) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE ON DELETE SET NULL;


--
-- Name: tbl_pesanbelihd_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanhd
    ADD CONSTRAINT tbl_pesanbelihd_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_pesandt_hd; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesandt
    ADD CONSTRAINT tbl_pesandt_hd FOREIGN KEY (notransaksi) REFERENCES tbl_pesanhd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_pesandt_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesandt
    ADD CONSTRAINT tbl_pesandt_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE;


--
-- Name: tbl_pesanhd_accdpkas; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanhd
    ADD CONSTRAINT tbl_pesanhd_accdpkas FOREIGN KEY (acc_dpkas) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_pesanhd_accdppsn; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanhd
    ADD CONSTRAINT tbl_pesanhd_accdppsn FOREIGN KEY (acc_dppesanan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_pesanhd_biaya_pot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanhd
    ADD CONSTRAINT tbl_pesanhd_biaya_pot FOREIGN KEY (acc_biaya_pot) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_pesanhd_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanhd
    ADD CONSTRAINT tbl_pesanhd_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_pesanhd_ktrtujuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanhd
    ADD CONSTRAINT tbl_pesanhd_ktrtujuan FOREIGN KEY (kantortujuan) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_pesanhd_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanhd
    ADD CONSTRAINT tbl_pesanhd_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_pesanhd_sales; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanhd
    ADD CONSTRAINT tbl_pesanhd_sales FOREIGN KEY (kodesales) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_pesanhd_supel; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanhd
    ADD CONSTRAINT tbl_pesanhd_supel FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_pesanrakitan_dt; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanrakitan
    ADD CONSTRAINT tbl_pesanrakitan_dt FOREIGN KEY (iddetailtrs) REFERENCES tbl_pesandt(iddetail) ON UPDATE CASCADE;


--
-- Name: tbl_pesanrakitan_hd; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanrakitan
    ADD CONSTRAINT tbl_pesanrakitan_hd FOREIGN KEY (notransaksi) REFERENCES tbl_pesanhd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_pesanrakitan_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanrakitan
    ADD CONSTRAINT tbl_pesanrakitan_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE;


--
-- Name: tbl_pesanrakitan_rakitan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanrakitan
    ADD CONSTRAINT tbl_pesanrakitan_rakitan FOREIGN KEY (kodeitemrakitan) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE;


--
-- Name: tbl_pesanrakitan_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pesanrakitan
    ADD CONSTRAINT tbl_pesanrakitan_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE;


--
-- Name: tbl_pointambil_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pointambil
    ADD CONSTRAINT tbl_pointambil_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_pointambil_pelanggan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_pointambil
    ADD CONSTRAINT tbl_pointambil_pelanggan FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_rb_hutang_retur; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_rb_hutang
    ADD CONSTRAINT tbl_rb_hutang_retur FOREIGN KEY (noretur) REFERENCES tbl_imhd(notransaksi) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_rb_hutang_trs; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_rb_hutang
    ADD CONSTRAINT tbl_rb_hutang_trs FOREIGN KEY (notrspot) REFERENCES tbl_imhd(notransaksi) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_rj_piutang_retur; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_rj_piutang
    ADD CONSTRAINT tbl_rj_piutang_retur FOREIGN KEY (noretur) REFERENCES tbl_ikhd(notransaksi) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_rj_piutang_trs; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_rj_piutang
    ADD CONSTRAINT tbl_rj_piutang_trs FOREIGN KEY (notrspot) REFERENCES tbl_ikhd(notransaksi) MATCH FULL ON UPDATE CASCADE;


--
-- Name: tbl_supel_fk; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_supel
    ADD CONSTRAINT tbl_supel_fk FOREIGN KEY (kdsubwil) REFERENCES tbl_supel_subwil(kode) ON UPDATE CASCADE;


--
-- Name: tbl_supel_wilayah; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_supel
    ADD CONSTRAINT tbl_supel_wilayah FOREIGN KEY (kdwilayah) REFERENCES tbl_supel_wil(kode) ON UPDATE CASCADE;


--
-- Name: tbl_supplier_fk_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_supel
    ADD CONSTRAINT tbl_supplier_fk_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) MATCH FULL;


--
-- Name: tbl_tagihikdt_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikdt
    ADD CONSTRAINT tbl_tagihikdt_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikdt_notransaksi; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikdt
    ADD CONSTRAINT tbl_tagihikdt_notransaksi FOREIGN KEY (notransaksi) REFERENCES tbl_tagihikhd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikdt_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikdt
    ADD CONSTRAINT tbl_tagihikdt_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_accdebit; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_accdebit FOREIGN KEY (acc_debit) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_accdppsn; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_accdppsn FOREIGN KEY (acc_dppesanan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_acckk; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_acckk FOREIGN KEY (acc_kk) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_accpot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_accpot FOREIGN KEY (acc_potongan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_bank_kd; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_bank_kd FOREIGN KEY (byr_debit_bank) REFERENCES tbl_bank(kodebank) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_bank_kk; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_bank_kk FOREIGN KEY (byr_kk_bank) REFERENCES tbl_bank(kodebank) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_biaya; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_biaya FOREIGN KEY (acc_biayalain) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_biaya_pot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_biaya_pot FOREIGN KEY (acc_biaya_pot) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_hpp; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_hpp FOREIGN KEY (acc_hpp) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_kantordari; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_kantordari FOREIGN KEY (kantordari) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_kredit; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_kredit FOREIGN KEY (acc_kredit) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_pajak; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_pajak FOREIGN KEY (acc_pajak) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_pajakppnbm; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_pajakppnbm FOREIGN KEY (acc_pajakppnbm) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_retur; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_retur FOREIGN KEY (notrsretur) REFERENCES tbl_tagihikhd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_supel; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_supel FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_tagihikhd_tunai; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihikhd_tunai FOREIGN KEY (acc_tunai) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimdt_fk_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimdt
    ADD CONSTRAINT tbl_tagihimdt_fk_kantor FOREIGN KEY (sakantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimdt_item; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimdt
    ADD CONSTRAINT tbl_tagihimdt_item FOREIGN KEY (kodeitem) REFERENCES tbl_item(kodeitem) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimdt_satuan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimdt
    ADD CONSTRAINT tbl_tagihimdt_satuan FOREIGN KEY (satuan) REFERENCES tbl_itemsatuan(satuan) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimdt_tagihimhd; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimdt
    ADD CONSTRAINT tbl_tagihimdt_tagihimhd FOREIGN KEY (notransaksi) REFERENCES tbl_tagihimhd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimhd_accbiaya; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_accbiaya FOREIGN KEY (acc_biayalain) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimhd_accdppsn; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_accdppsn FOREIGN KEY (acc_dppesanan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimhd_acchpp; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_acchpp FOREIGN KEY (acc_hpp) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimhd_acckredit; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_acckredit FOREIGN KEY (acc_kredit) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimhd_accpajak; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_accpajak FOREIGN KEY (acc_pajak) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimhd_accpot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_accpot FOREIGN KEY (acc_potongan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimhd_acctagihan; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_acctagihan FOREIGN KEY (acc_tagihan) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimhd_acctunai; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_acctunai FOREIGN KEY (acc_tunai) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimhd_biaya_pot; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_biaya_pot FOREIGN KEY (acc_biaya_pot) REFERENCES tbl_perkiraan(kodeacc) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimhd_kantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_kantor FOREIGN KEY (kodekantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimhd_kantortjn; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_kantortjn FOREIGN KEY (kantortujuan) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimhd_mu; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_mu FOREIGN KEY (matauang) REFERENCES tbl_matauang(matauang) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimhd_retur; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_retur FOREIGN KEY (notrsretur) REFERENCES tbl_tagihimhd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_tagihimhd_supel; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihimhd
    ADD CONSTRAINT tbl_tagihimhd_supel FOREIGN KEY (kodesupel) REFERENCES tbl_supel(kode) ON UPDATE CASCADE;


--
-- Name: tbl_tagihkhd_notransaksi_ko; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_tagihikhd
    ADD CONSTRAINT tbl_tagihkhd_notransaksi_ko FOREIGN KEY (notransaksi_ko) REFERENCES tbl_ikhd(notransaksi) ON UPDATE CASCADE;


--
-- Name: tbl_user_kelompokacc; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_user
    ADD CONSTRAINT tbl_user_kelompokacc FOREIGN KEY (kelompok) REFERENCES tbl_userg(kelompok) ON UPDATE CASCADE;


--
-- Name: tbl_user_loginkantor; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_user
    ADD CONSTRAINT tbl_user_loginkantor FOREIGN KEY (loginkantor) REFERENCES tbl_kantor(kodekantor) ON UPDATE CASCADE;


--
-- Name: tbl_userakses_klp; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_userakses
    ADD CONSTRAINT tbl_userakses_klp FOREIGN KEY (klpakses) REFERENCES tbl_userg(kelompok) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: tbl_usercus_acc_userg; Type: FK CONSTRAINT; Schema: public; Owner: sysi5adm
--

ALTER TABLE ONLY tbl_usercus_acc
    ADD CONSTRAINT tbl_usercus_acc_userg FOREIGN KEY (klpakses) REFERENCES tbl_userg(kelompok) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: public; Type: ACL; Schema: -; Owner: mainpower
--

REVOKE ALL ON SCHEMA public FROM PUBLIC;
REVOKE ALL ON SCHEMA public FROM mainpower;
GRANT ALL ON SCHEMA public TO mainpower;
GRANT ALL ON SCHEMA public TO PUBLIC;


--
-- PostgreSQL database dump complete
--

